package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/publication"
)

func (s *Server) adminQueue(c echo.Context) error {
	ctx := c.Request().Context()
	auths, err := s.Q.ListAuthorizationsByStatus(ctx, "pending")
	if err != nil {
		return err
	}
	authViews := make([]authorizationView, 0, len(auths))
	for _, a := range auths {
		v, err := s.authorizationView(c, dbgen.GetAuthorizationRow(a))
		if err != nil {
			return err
		}
		authViews = append(authViews, v)
	}
	pending, err := s.Q.ListListingFactsByStatus(ctx, "pending_review")
	if err != nil {
		return err
	}
	disputed, err := s.Q.ListListingFactsWithOpenDisputes(ctx)
	if err != nil {
		return err
	}
	live, err := s.Q.ListListingFactsByStatus(ctx, publication.StatusApproved)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"authorizations":    authViews,
		"pending_listings":  s.views(pending),
		"disputed_listings": s.views(disputed),
		"approved_listings": s.views(live),
	})
}

func (s *Server) adminListing(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	ctx := c.Request().Context()
	f, err := s.Q.GetListingFacts(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	if err != nil {
		return err
	}
	ev, err := s.Q.ListEvidenceByListing(ctx, &id)
	if err != nil {
		return err
	}
	files := make([]evidenceView, 0, len(ev))
	for _, e := range ev {
		files = append(files, evidenceView{e.ID, e.Claim, e.FileName, e.ContentType, e.SizeBytes})
	}
	type event struct {
		Kind      string    `json:"kind"`
		Detail    string    `json:"detail"`
		Actor     string    `json:"actor"`
		CreatedAt time.Time `json:"created_at"`
	}
	reviews, err := s.Q.ListVerificationEvents(ctx, id)
	if err != nil {
		return err
	}
	reviewOut := make([]event, 0, len(reviews))
	for _, r := range reviews {
		reviewOut = append(reviewOut, event{r.Claim + ": " + r.Outcome, r.Note, r.ActorEmail, r.CreatedAt})
	}
	history, err := s.Q.ListListingEvents(ctx, id)
	if err != nil {
		return err
	}
	historyOut := make([]event, 0, len(history))
	for _, h := range history {
		historyOut = append(historyOut, event{h.Kind, h.Detail, h.ActorEmail, h.CreatedAt})
	}
	disputes, err := s.Q.ListDisputesByListing(ctx, id)
	if err != nil {
		return err
	}
	type dispute struct {
		ID             int64     `json:"id"`
		Reason         string    `json:"reason"`
		Detail         string    `json:"detail"`
		Contact        string    `json:"contact"`
		Status         string    `json:"status"`
		ResolutionNote string    `json:"resolution_note"`
		CreatedAt      time.Time `json:"created_at"`
	}
	disputeOut := make([]dispute, 0, len(disputes))
	for _, d := range disputes {
		disputeOut = append(disputeOut, dispute{d.ID, d.Reason, d.Detail, d.ReporterContact, d.Status, d.ResolutionNote, d.CreatedAt})
	}
	return c.JSON(http.StatusOK, map[string]any{
		"listing": s.view(f), "evidence": files, "reviews": reviewOut, "history": historyOut, "disputes": disputeOut,
	})
}

func (s *Server) decideAuthorization(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Authorization request not found.")
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	if in.Decision != "approved" && in.Decision != "rejected" && in.Decision != "revoked" {
		return fail(c, http.StatusBadRequest, "Decision must be approved, rejected or revoked.")
	}
	u := currentUser(c)
	ctx := c.Request().Context()
	note := strings.TrimSpace(in.Note)
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		n, err := q.SetAuthorizationStatus(ctx, dbgen.SetAuthorizationStatusParams{
			ID: id, Status: in.Decision, ReviewNote: note, ReviewedBy: &u.ID, Now: ptr(s.Now()),
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return pgx.ErrNoRows
		}
		// The row above holds only the latest decision; this keeps all of them.
		return q.CreateAuthorizationEvent(ctx, dbgen.CreateAuthorizationEventParams{
			AuthorizationID: id, Status: in.Decision, Note: note, ActorUserID: u.ID, CreatedAt: s.Now(),
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, http.StatusNotFound, "Authorization request not found.")
	}
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func ptr[T any](v T) *T { return &v }

// recordClaim appends one review outcome for one claim. Recording "failed"
// on a live listing withholds it immediately, with no further action needed.
func (s *Server) recordClaim(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	var in struct {
		Claim   string `json:"claim"`
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	known := false
	for _, claim := range publication.RequiredClaims {
		known = known || string(claim) == in.Claim
	}
	if !known || (in.Outcome != publication.OutcomePassed && in.Outcome != publication.OutcomeFailed) {
		return fail(c, http.StatusBadRequest, "Choose a claim and an outcome.")
	}
	ctx := c.Request().Context()
	// "Stabilization documents reviewed" is shown to renters, so that claim
	// cannot pass without a document on file to have reviewed.
	if in.Claim == string(publication.ClaimStabilization) && in.Outcome == publication.OutcomePassed {
		n, err := s.Q.CountEvidenceForClaim(ctx, dbgen.CountEvidenceForClaimParams{ListingID: &id, Claim: in.Claim})
		if err != nil {
			return err
		}
		if n == 0 {
			return fail(c, http.StatusConflict, "No stabilization document has been uploaded for this listing, so this check cannot pass.")
		}
	}
	// The newest review of a claim decides it. Holding the listing row makes
	// reviews of one listing take their turn, so "newest" is the last one
	// recorded and two reviewers cannot cross.
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		if _, err := q.LockListing(ctx, id); err != nil {
			return err
		}
		return q.CreateVerificationEvent(ctx, dbgen.CreateVerificationEventParams{
			ListingID: id, Claim: in.Claim, Outcome: in.Outcome, Note: strings.TrimSpace(in.Note),
			ActorUserID: currentUser(c).ID, CreatedAt: s.Now(),
		})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, http.StatusNotFound, "Listing not found.")
	} else if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// decideListing approves or rejects a pending listing. Approval is refused
// unless authorization and every claim review are already in place; it does
// not refresh the advertiser's availability confirmation.
func (s *Server) decideListing(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Listing not found.")
	}
	var in struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	if in.Decision != "approved" && in.Decision != "rejected" {
		return fail(c, http.StatusBadRequest, "Decision must be approved or rejected.")
	}
	ctx := c.Request().Context()
	u := currentUser(c)
	var blockers []string
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		l, err := q.LockListing(ctx, id)
		if err != nil {
			return err
		}
		if l.Status != "pending_review" {
			return errTransition
		}
		if in.Decision == "approved" {
			f, err := q.GetListingFacts(ctx, id)
			if err != nil {
				return err
			}
			facts := factsOf(f)
			if facts.AuthorizationStatus != publication.AuthorizationApproved {
				blockers = append(blockers, "The advertiser's authorization for this building is not approved.")
			}
			for _, claim := range publication.RequiredClaims {
				if facts.Claims[claim] != publication.OutcomePassed {
					blockers = append(blockers, "Claim not passed: "+string(claim))
				}
			}
			if len(blockers) > 0 {
				return errTransition
			}
		}
		if err := q.SetListingStatus(ctx, dbgen.SetListingStatusParams{ID: id, Status: in.Decision, Now: s.Now()}); err != nil {
			return err
		}
		return s.logEvent(ctx, q, id, "review_"+in.Decision, &u.ID, strings.TrimSpace(in.Note))
	})
	if len(blockers) > 0 {
		return fail(c, http.StatusConflict, "This listing cannot be approved yet.", blockers...)
	}
	if err != nil {
		return s.actionError(c, err)
	}
	return c.NoContent(http.StatusNoContent)
}

// resolveDispute closes a report. Upholding it withdraws the listing;
// dismissing it lets the listing return if every other check still holds.
func (s *Server) resolveDispute(c echo.Context) error {
	id, ok := pathID(c, "id")
	if !ok {
		return fail(c, http.StatusNotFound, "Report not found.")
	}
	var in struct {
		Outcome string `json:"outcome"`
		Note    string `json:"note"`
	}
	if err := c.Bind(&in); err != nil {
		return fail(c, http.StatusBadRequest, "Invalid request.")
	}
	if in.Outcome != "dismissed" && in.Outcome != "upheld" {
		return fail(c, http.StatusBadRequest, "Outcome must be dismissed or upheld.")
	}
	ctx := c.Request().Context()
	u := currentUser(c)
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		d, err := q.GetDispute(ctx, id)
		if err != nil {
			return err
		}
		if d.Status != "open" {
			return errTransition
		}
		now := s.Now()
		if err := q.ResolveDispute(ctx, dbgen.ResolveDisputeParams{
			ID: id, Status: in.Outcome, ResolutionNote: strings.TrimSpace(in.Note), ResolvedBy: &u.ID, Now: &now,
		}); err != nil {
			return err
		}
		if in.Outcome == "upheld" {
			l, err := q.LockListing(ctx, d.ListingID)
			if err != nil {
				return err
			}
			if l.Status == "pending_review" || l.Status == "approved" || l.Status == "reserved" {
				if err := q.SetListingStatus(ctx, dbgen.SetListingStatusParams{ID: d.ListingID, Status: "withdrawn", Now: now}); err != nil {
					return err
				}
			}
		}
		return s.logEvent(ctx, q, d.ListingID, "dispute_"+in.Outcome, &u.ID, strings.TrimSpace(in.Note))
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fail(c, http.StatusNotFound, "Report not found.")
	}
	if errors.Is(err, errTransition) {
		return fail(c, http.StatusConflict, "This report is already resolved.")
	}
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
