package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/labstack/echo/v4"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/listingrules"
	"github.com/yegamble/hcr/api/internal/publication"
)

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func orgOf(c echo.Context) int64 { return *currentUser(c).OrganizationID }

func (s *Server) searchBuildings(c echo.Context) error {
	needle := listingrules.NormalizeAddress(c.QueryParam("q"))
	if len(needle) < 3 {
		return c.JSON(http.StatusOK, map[string]any{"buildings": []any{}})
	}
	// The needle is used inside LIKE; strip its wildcards.
	needle = strings.NewReplacer("%", "", "_", "").Replace(needle)
	rows, err := s.Q.SearchBuildings(c.Request().Context(), needle)
	if err != nil {
		return err
	}
	type building struct {
		ID        int64  `json:"id"`
		Borough   string `json:"borough"`
		Address   string `json:"address"`
		Zip       string `json:"zip"`
		HCRListed bool   `json:"hcr_listed"`
	}
	out := make([]building, 0, len(rows))
	for _, r := range rows {
		out = append(out, building{r.ID, r.Borough, r.DisplayAddress, r.Zip, r.HcrListed})
	}
	return c.JSON(http.StatusOK, map[string]any{"buildings": out})
}

type evidenceView struct {
	ID          int64  `json:"id"`
	Claim       string `json:"claim"`
	FileName    string `json:"file_name"`
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

type authorizationView struct {
	ID               int64          `json:"id"`
	OrganizationID   int64          `json:"organization_id"`
	OrganizationName string         `json:"organization_name"`
	BuildingID       int64          `json:"building_id"`
	Borough          string         `json:"borough"`
	Address          string         `json:"address"`
	HCRListed        bool           `json:"hcr_listed"`
	Relationship     string         `json:"relationship"`
	Status           string         `json:"status"`
	Note             string         `json:"note"`
	ReviewNote       string         `json:"review_note"`
	Evidence         []evidenceView `json:"evidence"`
}

func (s *Server) authorizationView(c echo.Context, r dbgen.GetAuthorizationRow) (authorizationView, error) {
	ev, err := s.Q.ListEvidenceByAuthorization(c.Request().Context(), &r.ID)
	if err != nil {
		return authorizationView{}, err
	}
	files := make([]evidenceView, 0, len(ev))
	for _, e := range ev {
		files = append(files, evidenceView{e.ID, e.Claim, e.FileName, e.ContentType, e.SizeBytes})
	}
	return authorizationView{
		ID: r.ID, OrganizationID: r.OrganizationID, OrganizationName: r.OrganizationName,
		BuildingID: r.BuildingID, Borough: r.Borough, Address: r.DisplayAddress, HCRListed: r.HcrListed,
		Relationship: r.Relationship, Status: r.Status, Note: r.Note, ReviewNote: r.ReviewNote, Evidence: files,
	}, nil
}

func (s *Server) listMyAuthorizations(c echo.Context) error {
	rows, err := s.Q.ListAuthorizationsByOrg(c.Request().Context(), orgOf(c))
	if err != nil {
		return err
	}
	out := make([]authorizationView, 0, len(rows))
	for _, r := range rows {
		v, err := s.authorizationView(c, dbgen.GetAuthorizationRow(r))
		if err != nil {
			return err
		}
		out = append(out, v)
	}
	return c.JSON(http.StatusOK, map[string]any{"authorizations": out})
}

var relationships = map[string]bool{"owner": true, "managing_agent": true, "authorized_broker": true}

func (s *Server) requestAuthorization(c echo.Context) error {
	var in struct {
		BuildingID   int64  `json:"building_id"`
		Relationship string `json:"relationship"`
		Note         string `json:"note"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	if !relationships[in.Relationship] {
		return fail(c, http.StatusBadRequest, "Choose your relationship to the property.")
	}
	if len(in.Note) > 2000 {
		return fail(c, http.StatusBadRequest, "Note is too long.")
	}
	ctx := c.Request().Context()
	if _, err := s.Q.GetBuilding(ctx, in.BuildingID); errors.Is(err, pgx.ErrNoRows) {
		return fail(c, http.StatusBadRequest, "Choose a building from the directory.")
	} else if err != nil {
		return err
	}
	id, err := s.Q.CreateAuthorization(ctx, dbgen.CreateAuthorizationParams{
		OrganizationID: orgOf(c), BuildingID: in.BuildingID, Relationship: in.Relationship, Note: strings.TrimSpace(in.Note),
	})
	if isUniqueViolation(err) {
		return fail(c, http.StatusConflict, "You have already requested authorization for this building.")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) listMyListings(c echo.Context) error {
	rows, err := s.Q.ListListingFactsByOrg(c.Request().Context(), orgOf(c))
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"listings": s.views(rows)})
}

var apartmentPattern = regexp.MustCompile(`^[A-Za-z0-9#][A-Za-z0-9 #./-]*$`)

func (s *Server) submitListing(c echo.Context) error {
	var in struct {
		BuildingID           int64   `json:"building_id"`
		Apartment            string  `json:"apartment"`
		Bedrooms             int32   `json:"bedrooms"`
		Bathrooms            float64 `json:"bathrooms"`
		MonthlyRentCents     int64   `json:"monthly_rent_cents"`
		TenantBrokerFeeCents int64   `json:"tenant_broker_fee_cents"`
		ApplicationFeeCents  int64   `json:"application_fee_cents"`
		SecurityDepositCents int64   `json:"security_deposit_cents"`
		OtherFees            string  `json:"other_fees"`
		Description          string  `json:"description"`
		ContactEmail         string  `json:"contact_email"`
		// Each statement is attested separately; all three are required.
		AttestVacant     bool `json:"attest_vacant"`
		AttestPossession bool `json:"attest_possession"`
		AttestReady      bool `json:"attest_ready"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	sub := listingrules.Submission{
		Bedrooms: in.Bedrooms, BathroomsHalf: int32(math.Round(in.Bathrooms * 2)),
		MonthlyRentCents: in.MonthlyRentCents, TenantBrokerFeeCents: in.TenantBrokerFeeCents,
		ApplicationFeeCents: in.ApplicationFeeCents, SecurityDepositCents: in.SecurityDepositCents,
		OtherFees: strings.TrimSpace(in.OtherFees), Description: strings.TrimSpace(in.Description),
		ContactEmail: strings.TrimSpace(in.ContactEmail),
	}
	problems := listingrules.Validate(sub)
	apartment := strings.TrimSpace(in.Apartment)
	normalizedApt := listingrules.NormalizeApartment(apartment)
	// The apartment number is shown to renters, so it is a number, not a note.
	if normalizedApt == "" || len(apartment) > 20 || !apartmentPattern.MatchString(apartment) {
		problems = append(problems, "Enter the exact apartment number, using only letters, numbers, spaces and - # . /")
	}
	problems = append(problems, listingrules.ScreenWording(apartment)...)
	if !in.AttestVacant {
		problems = append(problems, "Confirm the apartment is physically vacant: the previous occupants have moved out.")
	}
	if !in.AttestPossession {
		problems = append(problems, "Confirm you have lawful possession and no tenancy or possession claim prevents re-letting.")
	}
	if !in.AttestReady {
		problems = append(problems, "Confirm the apartment is ready and offered for a new tenancy now, not reserved or leased.")
	}
	if len(problems) > 0 {
		return fail(c, http.StatusBadRequest, "Please fix the following.", problems...)
	}

	ctx := c.Request().Context()
	u := currentUser(c)
	// Only an advertiser whose authority for the building has already been
	// reviewed may claim an apartment in it. Otherwise anyone could hold a
	// unit's single live-listing slot against its real owner.
	auth, err := s.Q.GetAuthorizationStatus(ctx, dbgen.GetAuthorizationStatusParams{OrganizationID: orgOf(c), BuildingID: in.BuildingID})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && auth.Status != publication.AuthorizationApproved) {
		return fail(c, http.StatusForbidden, "Your authorization for this building must be approved before you submit apartments in it.")
	}
	if err != nil {
		return err
	}
	if auth.Relationship == "authorized_broker" && sub.TenantBrokerFeeCents > 0 {
		return fail(c, http.StatusBadRequest, "Please fix the following.",
			"A broker authorized by the owner cannot charge the tenant a broker fee. Enter 0.")
	}

	var id int64
	err = s.inTx(ctx, func(q *dbgen.Queries) error {
		unitID, err := q.UpsertUnit(ctx, dbgen.UpsertUnitParams{BuildingID: in.BuildingID, Apartment: apartment, NormalizedApartment: normalizedApt})
		if err != nil {
			return err
		}
		id, err = q.CreateListing(ctx, dbgen.CreateListingParams{
			UnitID: unitID, OrganizationID: orgOf(c), Bedrooms: sub.Bedrooms, BathroomsHalf: sub.BathroomsHalf,
			MonthlyRentCents: sub.MonthlyRentCents, TenantBrokerFeeCents: sub.TenantBrokerFeeCents,
			ApplicationFeeCents: sub.ApplicationFeeCents, SecurityDepositCents: sub.SecurityDepositCents,
			OtherFees: sub.OtherFees, Description: sub.Description, ContactEmail: sub.ContactEmail,
			AttestedBy: u.ID, Now: s.Now(),
		})
		if err != nil {
			return err
		}
		return s.logEvent(ctx, q, id, "submitted", &u.ID, "vacancy, possession and readiness attested")
	})
	if isUniqueViolation(err) {
		return fail(c, http.StatusConflict, "This apartment already has an active listing.")
	}
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) managerListingAction(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	var in struct {
		Action string `json:"action"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	u := currentUser(c)
	if err := s.applyAdvertiserAction(c.Request().Context(), id, orgOf(c), in.Action, &u.ID, "dashboard"); err != nil {
		return s.actionError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

// createReconfirmLink issues a fresh single-purpose token, replacing any
// earlier one. Only its hash is stored, so it is shown exactly once. The link
// expires, and a listing in a final status cannot have one.
func (s *Server) createReconfirmLink(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	ctx := c.Request().Context()
	token, err := newToken()
	if err != nil {
		return err
	}
	err = s.inTx(ctx, func(q *dbgen.Queries) error {
		l, err := q.LockListing(ctx, id)
		if err != nil {
			return err
		}
		if l.OrganizationID != orgOf(c) {
			return pgx.ErrNoRows
		}
		if l.Status != "pending_review" && l.Status != "approved" && l.Status != "reserved" {
			return errTransition
		}
		hash := hashToken(token)
		return q.SetReconfirmToken(ctx, dbgen.SetReconfirmTokenParams{
			ID: id, ReconfirmTokenHash: &hash, ReconfirmTokenExpiresAt: ptr(s.Now().Add(reconfirmLinkLifetime)),
		})
	})
	if err != nil {
		return s.actionError(c, err)
	}
	return c.JSON(http.StatusCreated, map[string]string{"token": token})
}

var evidenceClaims = map[string]bool{
	"authorization": true, "unit_identity": true, "physical_vacancy": true,
	"possession": true, "ready_available": true, "stabilization": true,
}

var evidenceTypes = map[string]bool{"application/pdf": true, "image/jpeg": true, "image/png": true}

// uploadEvidence stores a private review document. Evidence is never part of
// a public listing and is only readable by its organization and admins.
func (s *Server) uploadEvidence(c echo.Context) error {
	ctx := c.Request().Context()
	u := currentUser(c)
	claim := c.FormValue("claim")
	if !evidenceClaims[claim] {
		return fail(c, http.StatusBadRequest, "Choose what this document supports.")
	}
	listingID, _ := strconv.ParseInt(c.FormValue("listing_id"), 10, 64)
	authorizationID, _ := strconv.ParseInt(c.FormValue("authorization_id"), 10, 64)
	params := dbgen.CreateEvidenceParams{OrganizationID: orgOf(c), Claim: claim, UploadedBy: u.ID}
	switch {
	case claim == "authorization" && authorizationID > 0 && listingID == 0:
		a, err := s.Q.GetAuthorization(ctx, authorizationID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && a.OrganizationID != orgOf(c)) {
			return fail(c, http.StatusNotFound, "Authorization request not found.")
		}
		if err != nil {
			return err
		}
		params.AuthorizationID = &authorizationID
	case claim != "authorization" && listingID > 0 && authorizationID == 0:
		f, err := s.Q.GetListingFacts(ctx, listingID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && f.OrganizationID != orgOf(c)) {
			return fail(c, http.StatusNotFound, "Listing not found.")
		}
		if err != nil {
			return err
		}
		params.ListingID = &listingID
	default:
		return fail(c, http.StatusBadRequest, "Attach the document to a listing or to an authorization request.")
	}

	fh, err := c.FormFile("file")
	if err != nil {
		return fail(c, http.StatusBadRequest, "Choose a file to upload.")
	}
	if fh.Size > maxEvidenceBytes {
		return fail(c, http.StatusRequestEntityTooLarge, "Files must be 10 MB or smaller.")
	}
	src, err := fh.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, maxEvidenceBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxEvidenceBytes {
		return fail(c, http.StatusRequestEntityTooLarge, "Files must be 10 MB or smaller.")
	}
	// Trust the bytes, not the client's declared type.
	contentType := http.DetectContentType(data)
	if !evidenceTypes[contentType] {
		return fail(c, http.StatusUnsupportedMediaType, "Upload a PDF, JPEG or PNG.")
	}

	keyBytes := make([]byte, 16)
	if _, err := rand.Read(keyBytes); err != nil {
		return err
	}
	params.StorageKey = hex.EncodeToString(keyBytes)
	params.FileName = filepath.Base(fh.Filename)
	params.ContentType = contentType
	params.SizeBytes = int64(len(data))

	if err := os.MkdirAll(s.EvidenceDir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(s.EvidenceDir, params.StorageKey)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	id, err := s.Q.CreateEvidence(ctx, params)
	if err != nil {
		_ = os.Remove(path)
		return err
	}
	return c.JSON(http.StatusCreated, map[string]int64{"id": id})
}

func (s *Server) downloadEvidence(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Document not found.")
	}
	u := currentUser(c)
	e, err := s.Q.GetEvidence(c.Request().Context(), id)
	if errors.Is(err, pgx.ErrNoRows) ||
		(err == nil && u.Role != roleAdmin && (u.OrganizationID == nil || *u.OrganizationID != e.OrganizationID)) {
		return fail(c, http.StatusNotFound, "Document not found.")
	}
	if err != nil {
		return err
	}
	c.Response().Header().Set("Content-Type", e.ContentType)
	return c.Attachment(filepath.Join(s.EvidenceDir, e.StorageKey), e.FileName)
}
