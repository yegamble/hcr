package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
	"golang.org/x/crypto/bcrypt"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/listingrules"
	"github.com/yegamble/hcr/api/internal/publication"
)

// publicListing is everything a renter may see. It carries no evidence,
// no review notes and no internal reasons.
type publicListing struct {
	ID                      int64     `json:"id"`
	Borough                 string    `json:"borough"`
	Address                 string    `json:"address"`
	Zip                     string    `json:"zip"`
	Apartment               string    `json:"apartment"`
	Bedrooms                int32     `json:"bedrooms"`
	Bathrooms               float64   `json:"bathrooms"`
	MonthlyRentCents        int64     `json:"monthly_rent_cents"`
	TenantBrokerFeeCents    int64     `json:"tenant_broker_fee_cents"`
	ApplicationFeeCents     int64     `json:"application_fee_cents"`
	SecurityDepositCents    int64     `json:"security_deposit_cents"`
	OtherFees               string    `json:"other_fees"`
	Description             string    `json:"description"`
	AdvertiserName          string    `json:"advertiser_name"`
	ContactEmail            string    `json:"contact_email"`
	AvailabilityConfirmedAt time.Time `json:"availability_confirmed_at"`
	ConfirmationExpiresAt   time.Time `json:"confirmation_expires_at"`
	Labels                  []string  `json:"labels"`
}

// Labels say exactly what was checked and by whom. Nothing here was inspected
// in person and nothing is endorsed by HCR, so no label may say so.
var publicLabels = []string{
	"Vacancy confirmed by management",
	"Stabilization documents reviewed",
}

func (s *Server) toPublic(f dbgen.ListingFact) publicListing {
	return publicListing{
		ID: f.ID, Borough: f.Borough, Address: f.DisplayAddress, Zip: f.Zip, Apartment: f.Apartment,
		Bedrooms: f.Bedrooms, Bathrooms: float64(f.BathroomsHalf) / 2,
		MonthlyRentCents: f.MonthlyRentCents, TenantBrokerFeeCents: f.TenantBrokerFeeCents,
		ApplicationFeeCents: f.ApplicationFeeCents, SecurityDepositCents: f.SecurityDepositCents,
		OtherFees: f.OtherFees, Description: f.Description, AdvertiserName: f.OrganizationName,
		ContactEmail: f.ContactEmail, AvailabilityConfirmedAt: f.AvailabilityConfirmedAt,
		ConfirmationExpiresAt: publication.ExpiresAt(f.AvailabilityConfirmedAt, s.ConfirmationWindow),
		Labels:                publicLabels,
	}
}

func (s *Server) eligible(f dbgen.ListingFact) bool {
	return publication.Eligible(factsOf(f), s.Now(), s.ConfirmationWindow)
}

func (s *Server) searchListings(c echo.Context) error {
	rows, err := s.Q.ListListingFactsByStatus(c.Request().Context(), publication.StatusApproved)
	if err != nil {
		return err
	}
	borough, filterBorough := listingrules.NormalizeBorough(c.QueryParam("borough"))
	maxRent, _ := strconv.ParseInt(c.QueryParam("max_rent"), 10, 64)
	minBeds, _ := strconv.ParseInt(c.QueryParam("min_bedrooms"), 10, 32)
	exactBeds, bedsErr := strconv.ParseInt(c.QueryParam("bedrooms"), 10, 32)
	needle := strings.ToLower(strings.TrimSpace(c.QueryParam("q")))

	out := make([]publicListing, 0, len(rows))
	for _, f := range rows {
		if !s.eligible(f) {
			continue
		}
		if filterBorough && f.Borough != borough {
			continue
		}
		if maxRent > 0 && maxRent <= math.MaxInt64/100 && f.MonthlyRentCents > maxRent*100 {
			continue
		}
		if int64(f.Bedrooms) < minBeds || (bedsErr == nil && int64(f.Bedrooms) != exactBeds) {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(f.DisplayAddress+" "+f.Borough+" "+f.Zip), needle) {
			continue
		}
		out = append(out, s.toPublic(f))
	}
	sort.SliceStable(out, func(i, j int) bool {
		switch c.QueryParam("sort") {
		case "rent_asc":
			return out[i].MonthlyRentCents < out[j].MonthlyRentCents
		case "rent_desc":
			return out[i].MonthlyRentCents > out[j].MonthlyRentCents
		}
		return out[i].AvailabilityConfirmedAt.After(out[j].AvailabilityConfirmedAt)
	})
	return c.JSON(http.StatusOK, map[string]any{"listings": out})
}

// publicFacts loads a listing only if it is publishable right now. Every
// other case is indistinguishable from "not found" to the public.
func (s *Server) publicFacts(ctx context.Context, id int64) (dbgen.ListingFact, bool, error) {
	f, err := s.Q.GetListingFacts(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return f, false, nil
	}
	if err != nil {
		return f, false, err
	}
	return f, s.eligible(f), nil
}

func (s *Server) getPublicListing(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not available.")
	}
	f, ok, err := s.publicFacts(c.Request().Context(), id)
	if err != nil {
		return err
	}
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not available.")
	}
	return c.JSON(http.StatusOK, s.toPublic(f))
}

var disputeReasons = map[string]bool{"occupied": true, "already_rented": true, "stabilization_disputed": true, "other": true}

// reportListing opens a dispute, which suppresses the listing immediately
// until an admin resolves it.
func (s *Server) reportListing(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not available.")
	}
	var in struct {
		Reason  string `json:"reason"`
		Detail  string `json:"detail"`
		Contact string `json:"contact"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	if !disputeReasons[in.Reason] {
		return fail(c, http.StatusBadRequest, "Choose a reason for the report.")
	}
	if len(in.Detail) > 2000 || len(in.Contact) > 200 {
		return fail(c, http.StatusBadRequest, "Report is too long.")
	}
	ctx := c.Request().Context()
	// Only currently public listings can be reported, so reports cannot be
	// used to probe for unpublished listings.
	if _, ok, err := s.publicFacts(ctx, id); err != nil {
		return err
	} else if !ok {
		return fail(c, http.StatusNotFound, "Listing not available.")
	}
	if allowed, err := s.reportLimit.Allow(c.RealIP()); err != nil {
		return err
	} else if !allowed {
		return fail(c, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
	}
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		if _, err := q.CreateDispute(ctx, dbgen.CreateDisputeParams{
			ListingID: id, Reason: in.Reason, Detail: strings.TrimSpace(in.Detail),
			ReporterContact: strings.TrimSpace(in.Contact), CreatedAt: s.Now(),
		}); err != nil {
			return err
		}
		return s.logEvent(ctx, q, id, "dispute_opened", nil, in.Reason)
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]string{"status": "received"})
}

// ---- advertiser actions, shared by the dashboard and the reconfirm link ----

var errTransition = errors.New("action not allowed in the listing's current state")

// applyAdvertiserAction performs one of the four reconfirmation actions.
// orgID, when non-zero, must own the listing.
func (s *Server) applyAdvertiserAction(ctx context.Context, listingID, orgID int64, action string, actor *int64, via string) error {
	return s.inTx(ctx, func(q *dbgen.Queries) error {
		l, err := q.LockListing(ctx, listingID)
		if err != nil {
			return err
		}
		if orgID != 0 && l.OrganizationID != orgID {
			return pgx.ErrNoRows
		}
		now := s.Now()
		allowed := func(states ...string) bool {
			for _, st := range states {
				if st == l.Status {
					return true
				}
			}
			return false
		}
		switch action {
		case "confirm":
			// "Still vacant and available": a fresh dated statement by the advertiser.
			if !allowed("pending_review", "approved", "reserved") {
				return errTransition
			}
			if err := q.ConfirmListingAvailability(ctx, dbgen.ConfirmListingAvailabilityParams{ID: listingID, Now: now}); err != nil {
				return err
			}
			if l.Status == "reserved" {
				if err := q.SetListingStatus(ctx, dbgen.SetListingStatusParams{ID: listingID, Status: "approved", Now: now}); err != nil {
					return err
				}
			}
			return s.logEvent(ctx, q, listingID, "availability_confirmed", actor, via)
		case "reserved":
			if !allowed("approved") {
				return errTransition
			}
		case "leased":
			if !allowed("approved", "reserved") {
				return errTransition
			}
		case "withdrawn":
			if !allowed("pending_review", "approved", "reserved") {
				return errTransition
			}
		default:
			return errTransition
		}
		if err := q.SetListingStatus(ctx, dbgen.SetListingStatusParams{ID: listingID, Status: action, Now: now}); err != nil {
			return err
		}
		return s.logEvent(ctx, q, listingID, "marked_"+action, actor, via)
	})
}

func (s *Server) actionError(c echo.Context, err error) error {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return fail(c, http.StatusNotFound, "Listing not found.")
	case errors.Is(err, errTransition):
		return fail(c, http.StatusConflict, "That action is not available for this listing right now.")
	}
	return err
}

type reconfirmView struct {
	Address                 string    `json:"address"`
	Apartment               string    `json:"apartment"`
	Status                  string    `json:"status"`
	AvailabilityConfirmedAt time.Time `json:"availability_confirmed_at"`
	ConfirmationExpiresAt   time.Time `json:"confirmation_expires_at"`
	Public                  bool      `json:"public"`
}

func (s *Server) reconfirmListing(c echo.Context) (dbgen.ListingFact, bool, error) {
	hash := hashToken(c.Param("token"))
	ctx := c.Request().Context()
	id, err := s.Q.GetListingIDByReconfirmToken(ctx, dbgen.GetListingIDByReconfirmTokenParams{ReconfirmTokenHash: &hash, Now: s.Now()})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbgen.ListingFact{}, false, nil
	}
	if err != nil {
		return dbgen.ListingFact{}, false, err
	}
	f, err := s.Q.GetListingFacts(ctx, id)
	return f, err == nil, err
}

func (s *Server) writeReconfirm(c echo.Context, f dbgen.ListingFact) error {
	return c.JSON(http.StatusOK, reconfirmView{
		Address: f.DisplayAddress, Apartment: f.Apartment, Status: f.Status,
		AvailabilityConfirmedAt: f.AvailabilityConfirmedAt,
		ConfirmationExpiresAt:   publication.ExpiresAt(f.AvailabilityConfirmedAt, s.ConfirmationWindow),
		Public:                  s.eligible(f),
	})
}

func (s *Server) getReconfirm(c echo.Context) error {
	f, ok, err := s.reconfirmListing(c)
	if err != nil {
		return err
	}
	if !ok {
		return fail(c, http.StatusNotFound, "This link is no longer valid.")
	}
	return s.writeReconfirm(c, f)
}

func (s *Server) postReconfirm(c echo.Context) error {
	f, ok, err := s.reconfirmListing(c)
	if err != nil {
		return err
	}
	if !ok {
		return fail(c, http.StatusNotFound, "This link is no longer valid.")
	}
	var in struct {
		Action string `json:"action"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	ctx := c.Request().Context()
	if err := s.applyAdvertiserAction(ctx, f.ID, 0, in.Action, nil, "reconfirm link"); err != nil {
		return s.actionError(c, err)
	}
	f, err = s.Q.GetListingFacts(ctx, f.ID)
	if err != nil {
		return err
	}
	return s.writeReconfirm(c, f)
}

// ---- accounts ----

type authResponse struct {
	Token string      `json:"token"`
	User  sessionUser `json:"-"`
}

func (s *Server) startSession(ctx context.Context, q *dbgen.Queries, userID int64) (string, error) {
	token, err := newToken()
	if err != nil {
		return "", err
	}
	return token, q.CreateSession(ctx, dbgen.CreateSessionParams{
		TokenHash: hashToken(token), UserID: userID, ExpiresAt: s.Now().Add(sessionLifetime),
	})
}

func (s *Server) signup(c echo.Context) error {
	var in struct {
		Email            string `json:"email"`
		Password         string `json:"password"`
		OrganizationName string `json:"organization_name"`
		OrganizationKind string `json:"organization_kind"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.OrganizationName = strings.TrimSpace(in.OrganizationName)
	var problems []string
	if !strings.Contains(in.Email, "@") || len(in.Email) > 254 {
		problems = append(problems, "Enter a valid email address.")
	}
	if len(in.Password) < 10 || len(in.Password) > 72 {
		problems = append(problems, "Password must be 10 to 72 characters.")
	}
	if in.OrganizationName == "" || len(in.OrganizationName) > 200 {
		problems = append(problems, "Enter your company name.")
	}
	if in.OrganizationKind != "owner" && in.OrganizationKind != "manager" && in.OrganizationKind != "broker" {
		problems = append(problems, "Choose owner, manager or broker.")
	}
	// The company name is shown to renters as the advertiser.
	problems = append(problems, listingrules.ScreenWording(in.OrganizationName)...)
	if len(problems) > 0 {
		return fail(c, http.StatusBadRequest, "Please fix the following.", problems...)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	var token string
	err = s.inTx(ctx, func(q *dbgen.Queries) error {
		orgID, err := q.CreateOrganization(ctx, dbgen.CreateOrganizationParams{Name: in.OrganizationName, Kind: in.OrganizationKind})
		if err != nil {
			return err
		}
		userID, err := q.CreateUser(ctx, dbgen.CreateUserParams{
			Email: in.Email, PasswordHash: string(hash), Role: roleManager, OrganizationID: &orgID,
		})
		if err != nil {
			return err
		}
		token, err = s.startSession(ctx, q, userID)
		return err
	})
	if isUniqueViolation(err) {
		return fail(c, http.StatusConflict, "An account with that email already exists.")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, authResponse{Token: token})
}

// A fixed hash to compare against when the email is unknown, so response
// time does not reveal which emails have accounts.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

func (s *Server) login(c echo.Context) error {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	ctx := c.Request().Context()
	u, err := s.Q.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(in.Email)))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	hash := dummyHash
	if err == nil {
		hash = []byte(u.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		return fail(c, http.StatusUnauthorized, "Email or password is incorrect.")
	}
	token, err := s.startSession(ctx, s.Q, u.ID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, authResponse{Token: token})
}

func (s *Server) logout(c echo.Context) error {
	if err := s.Q.DeleteSession(c.Request().Context(), hashToken(c.Get("token").(string))); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (s *Server) me(c echo.Context) error {
	u := currentUser(c)
	return c.JSON(http.StatusOK, map[string]any{
		"id": u.ID, "email": u.Email, "role": u.Role,
		"organization_id": u.OrganizationID, "organization_name": u.OrganizationName,
	})
}
