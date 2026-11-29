// Package httpapi is the JSON API. The Next.js frontend is a client of it and
// never touches the database or decides publication itself.
package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/publication"
)

const (
	roleManager = "manager"
	roleAdmin   = "admin"

	sessionLifetime       = 14 * 24 * time.Hour
	reconfirmLinkLifetime = 14 * 24 * time.Hour
	maxEvidenceBytes      = 10 << 20
)

// Server holds the dependencies shared by every handler.
type Server struct {
	Pool               *pgxpool.Pool
	Q                  *dbgen.Queries
	Now                func() time.Time
	ConfirmationWindow time.Duration
	EvidenceDir        string

	reportLimit middleware.RateLimiterStore
}

type sessionUser = dbgen.GetSessionUserRow

type apiError struct {
	Error    string   `json:"error"`
	Problems []string `json:"problems,omitempty"`
}

func fail(c echo.Context, status int, msg string, problems ...string) error {
	return c.JSON(status, apiError{Error: msg, Problems: problems})
}

// perClient limits how often one client address may call an endpoint: burst
// requests at once, refilled evenly over the given period. State is held in
// memory, so it is per process and resets on restart.
func limiterStore(burst int, per time.Duration) middleware.RateLimiterStore {
	return middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
		Rate: rate.Limit(float64(burst) / per.Seconds()), Burst: burst, ExpiresIn: 2 * per,
	})
}

func perClient(burst int, per time.Duration) echo.MiddlewareFunc {
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store: limiterStore(burst, per),
		DenyHandler: func(c echo.Context, _ string, _ error) error {
			return fail(c, http.StatusTooManyRequests, "Too many attempts. Please try again later.")
		},
	})
}

// Routes builds the HTTP handler.
func (s *Server) Routes() *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	// The client address is the direct peer unless that peer is on a loopback
	// or private network (the web frontend or a proxy), in which case the
	// address it forwards is used. A caller on the public internet cannot pick
	// its own address by sending X-Forwarded-For.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("12M"))
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Availability must never be served from a cache.
			c.Response().Header().Set("Cache-Control", "no-store")
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			return next(c)
		}
	})

	e.GET("/healthz", func(c echo.Context) error { return c.JSON(http.StatusOK, map[string]string{"status": "ok"}) })

	v1 := e.Group("/api/v1")
	v1.GET("/listings", s.searchListings)
	v1.GET("/listings/:id", s.getPublicListing)
	// A report hides a listing at once, so one client may only take down a
	// few. The handler counts only reports that hide something: requests for
	// listings that are not public must not use up a renter's allowance.
	s.reportLimit = limiterStore(5, time.Hour)
	v1.POST("/listings/:id/reports", s.reportListing)
	v1.GET("/reconfirm/:token", s.getReconfirm)
	v1.POST("/reconfirm/:token", s.postReconfirm)

	v1.POST("/auth/signup", s.signup, perClient(10, time.Minute))
	v1.POST("/auth/login", s.login, perClient(10, time.Minute))
	v1.POST("/auth/logout", s.logout, s.requireRole())
	v1.GET("/me", s.me, s.requireRole())
	v1.GET("/evidence/:id/file", s.downloadEvidence, s.requireRole())

	mgr := v1.Group("/manager", s.requireRole(roleManager))
	mgr.GET("/buildings", s.searchBuildings)
	mgr.GET("/authorizations", s.listMyAuthorizations)
	mgr.POST("/authorizations", s.requestAuthorization)
	mgr.GET("/listings", s.listMyListings)
	mgr.POST("/listings", s.submitListing)
	mgr.POST("/listings/:id/status", s.managerListingAction)
	mgr.POST("/listings/:id/reconfirm-link", s.createReconfirmLink)
	mgr.POST("/evidence", s.uploadEvidence)

	adm := v1.Group("/admin", s.requireRole(roleAdmin))
	adm.GET("/queue", s.adminQueue)
	adm.GET("/listings/:id", s.adminListing)
	adm.POST("/authorizations/:id/decision", s.decideAuthorization)
	adm.POST("/listings/:id/claims", s.recordClaim)
	adm.POST("/listings/:id/decision", s.decideListing)
	adm.POST("/disputes/:id/resolve", s.resolveDispute)
	return e
}

// requireRole authenticates the bearer session and, if roles are given,
// requires the user to hold one of them.
func (s *Server) requireRole(roles ...string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			token, ok := strings.CutPrefix(c.Request().Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" {
				return fail(c, http.StatusUnauthorized, "Sign in required.")
			}
			u, err := s.Q.GetSessionUser(c.Request().Context(), dbgen.GetSessionUserParams{
				TokenHash: hashToken(token), Now: s.Now(),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return fail(c, http.StatusUnauthorized, "Sign in required.")
			}
			if err != nil {
				return err
			}
			if len(roles) > 0 {
				allowed := false
				for _, r := range roles {
					allowed = allowed || r == u.Role
				}
				if !allowed {
					return fail(c, http.StatusForbidden, "You do not have access to this.")
				}
			}
			c.Set("user", u)
			c.Set("token", token)
			return next(c)
		}
	}
}

func currentUser(c echo.Context) sessionUser { return c.Get("user").(sessionUser) }

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func pathID(c echo.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	return id, err == nil && id > 0
}

// inTx runs fn with queries bound to one transaction.
func (s *Server) inTx(ctx context.Context, fn func(q *dbgen.Queries) error) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error { return fn(s.Q.WithTx(tx)) })
}

// listingView is the advertiser/admin view of a listing: the raw facts plus
// the publication rule's current verdict on them.
type listingView struct {
	ID                      int64             `json:"id"`
	Status                  string            `json:"status"`
	BuildingID              int64             `json:"building_id"`
	Borough                 string            `json:"borough"`
	Address                 string            `json:"address"`
	Zip                     string            `json:"zip"`
	Apartment               string            `json:"apartment"`
	Bedrooms                int32             `json:"bedrooms"`
	Bathrooms               float64           `json:"bathrooms"`
	MonthlyRentCents        int64             `json:"monthly_rent_cents"`
	TenantBrokerFeeCents    int64             `json:"tenant_broker_fee_cents"`
	ApplicationFeeCents     int64             `json:"application_fee_cents"`
	SecurityDepositCents    int64             `json:"security_deposit_cents"`
	OtherFees               string            `json:"other_fees"`
	Description             string            `json:"description"`
	ContactEmail            string            `json:"contact_email"`
	OrganizationID          int64             `json:"organization_id"`
	OrganizationName        string            `json:"organization_name"`
	AuthorizationStatus     string            `json:"authorization_status"`
	Claims                  map[string]string `json:"claims"`
	OpenDisputes            int64             `json:"open_disputes"`
	AttestedAt              time.Time         `json:"attested_at"`
	AvailabilityConfirmedAt time.Time         `json:"availability_confirmed_at"`
	ConfirmationExpiresAt   time.Time         `json:"confirmation_expires_at"`
	Public                  bool              `json:"public"`
	WithheldReasons         []string          `json:"withheld_reasons"`
}

func factsOf(f dbgen.ListingFact) publication.Facts {
	claims := map[publication.Claim]string{}
	// Malformed claims simply leave the map empty, which withholds the listing.
	_ = json.Unmarshal(f.Claims, &claims)
	return publication.Facts{
		Status:                  f.Status,
		AuthorizationStatus:     f.AuthorizationStatus,
		Claims:                  claims,
		AvailabilityConfirmedAt: f.AvailabilityConfirmedAt,
		OpenDisputes:            f.OpenDisputes,
	}
}

func (s *Server) view(f dbgen.ListingFact) listingView {
	facts := factsOf(f)
	reasons := publication.Evaluate(facts, s.Now(), s.ConfirmationWindow)
	withheld := make([]string, 0, len(reasons))
	for _, r := range reasons {
		withheld = append(withheld, string(r))
	}
	claims := map[string]string{}
	for k, v := range facts.Claims {
		claims[string(k)] = v
	}
	return listingView{
		ID: f.ID, Status: f.Status, BuildingID: f.BuildingID, Borough: f.Borough, Address: f.DisplayAddress,
		Zip: f.Zip, Apartment: f.Apartment, Bedrooms: f.Bedrooms, Bathrooms: float64(f.BathroomsHalf) / 2,
		MonthlyRentCents: f.MonthlyRentCents, TenantBrokerFeeCents: f.TenantBrokerFeeCents,
		ApplicationFeeCents: f.ApplicationFeeCents, SecurityDepositCents: f.SecurityDepositCents,
		OtherFees: f.OtherFees, Description: f.Description, ContactEmail: f.ContactEmail,
		OrganizationID: f.OrganizationID, OrganizationName: f.OrganizationName,
		AuthorizationStatus: f.AuthorizationStatus, Claims: claims, OpenDisputes: f.OpenDisputes,
		AttestedAt: f.AttestedAt, AvailabilityConfirmedAt: f.AvailabilityConfirmedAt,
		ConfirmationExpiresAt: publication.ExpiresAt(f.AvailabilityConfirmedAt, s.ConfirmationWindow),
		Public:                len(reasons) == 0, WithheldReasons: withheld,
	}
}

func (s *Server) views(rows []dbgen.ListingFact) []listingView {
	out := make([]listingView, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.view(r))
	}
	return out
}

func (s *Server) logEvent(ctx context.Context, q *dbgen.Queries, listingID int64, kind string, actor *int64, detail string) error {
	return q.CreateListingEvent(ctx, dbgen.CreateListingEventParams{
		ListingID: listingID, Kind: kind, ActorUserID: actor, Detail: detail, CreatedAt: s.Now(),
	})
}
