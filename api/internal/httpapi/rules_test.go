package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/publication"
)

func TestMalformedClaimsWithholdTheListing(t *testing.T) {
	f := factsOf(dbgen.ListingFact{Status: "approved", AuthorizationStatus: "approved", Claims: []byte("not json")})
	if len(f.Claims) != 0 {
		t.Fatalf("malformed claims produced %v", f.Claims)
	}
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	f.AvailabilityConfirmedAt = now
	if publication.Eligible(f, now, time.Hour) {
		t.Fatal("a listing with unreadable claims must not be eligible")
	}
}

func TestEveryClaimIsRequiredSeparately(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	public := fmt.Sprintf("/listings/%d", id)
	claims := fmt.Sprintf("/admin/listings/%d/claims", id)
	for _, claim := range publication.RequiredClaims {
		h.must(204, "POST", claims, h.admin, map[string]string{"claim": string(claim), "outcome": "failed"}, nil)
		h.must(404, "GET", public, "", nil, nil)
		if n := h.publicCount(); n != 0 {
			t.Fatalf("%s failed but listing still in search", claim)
		}
		h.must(204, "POST", claims, h.admin, map[string]string{"claim": string(claim), "outcome": "passed"}, nil)
		h.must(200, "GET", public, "", nil, nil)
	}
	h.must(400, "POST", claims, h.admin, map[string]string{"claim": "inspected", "outcome": "passed"}, nil)
}

// The newest review of a claim decides it, even if the server clock was
// stepped backwards between the two reviews.
func TestLatestClaimReviewWinsWhenClockStepsBack(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	public := fmt.Sprintf("/listings/%d", id)
	claims := fmt.Sprintf("/admin/listings/%d/claims", id)
	start := h.now

	h.now = start.Add(time.Hour)
	h.must(204, "POST", claims, h.admin, map[string]string{"claim": "physical_vacancy", "outcome": "passed"}, nil)
	h.now = start
	h.must(204, "POST", claims, h.admin, map[string]string{"claim": "physical_vacancy", "outcome": "failed"}, nil)

	h.must(404, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("listing public after its vacancy check failed (%d)", n)
	}
}

func TestConfirmationWindowBoundary(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	public := fmt.Sprintf("/listings/%d", id)
	confirmed := h.now

	h.now = confirmed.Add(48*time.Hour - time.Second)
	h.must(200, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 1 {
		t.Fatalf("listing dropped from search before expiry (%d)", n)
	}
	h.now = confirmed.Add(48 * time.Hour)
	h.must(404, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("listing in search at the expiry instant (%d)", n)
	}

	// The window is configuration, and a shorter one applies at once.
	h.server.ConfirmationWindow = 6 * time.Hour
	h.now = confirmed.Add(6*time.Hour - time.Second)
	h.must(200, "GET", public, "", nil, nil)
	h.now = confirmed.Add(6 * time.Hour)
	h.must(404, "GET", public, "", nil, nil)

	// A clock earlier than the confirmation does not make it valid.
	h.now = confirmed.Add(-time.Minute)
	h.must(404, "GET", public, "", nil, nil)
}

func TestStatusTransitions(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	building := h.authorize(manager, "101+fictional", "managing_agent")
	act := func(want int, id int64, action string) {
		t.Helper()
		h.must(want, "POST", fmt.Sprintf("/manager/listings/%d/status", id), manager, map[string]string{"action": action}, nil)
	}
	decide := func(want int, id int64, decision string) {
		t.Helper()
		h.must(want, "POST", fmt.Sprintf("/admin/listings/%d/decision", id), h.admin, map[string]string{"decision": decision}, nil)
	}
	gone := func(id int64) {
		t.Helper()
		h.must(404, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)
	}

	// A pending listing cannot be reserved or leased, and a rejected one is final.
	var pending struct{ ID int64 }
	h.must(201, "POST", "/manager/listings", manager, listingBody(building, "1A"), &pending)
	act(409, pending.ID, "reserved")
	act(409, pending.ID, "leased")
	act(409, pending.ID, "published")
	decide(204, pending.ID, "rejected")
	gone(pending.ID)
	act(409, pending.ID, "confirm")
	// Even with every check passed, a rejected listing cannot be approved.
	h.upload(manager, pending.ID, "stabilization", "rider.pdf", []byte("%PDF-1.4 fictional rider"))
	h.passAllClaims(pending.ID)
	decide(409, pending.ID, "approved")
	gone(pending.ID)

	// Reserved hides; leased is final and later review passes cannot revive it.
	id := h.approvedListing(manager, "1B")
	act(204, id, "reserved")
	gone(id)
	act(409, id, "reserved")
	act(204, id, "leased")
	gone(id)
	for _, action := range []string{"confirm", "reserved", "leased", "withdrawn"} {
		act(409, id, action)
	}
	decide(409, id, "approved")
	h.passAllClaims(id)
	gone(id)

	// Withdrawn is final too, and frees the apartment for a new submission.
	id = h.approvedListing(manager, "1C")
	act(204, id, "withdrawn")
	gone(id)
	act(409, id, "confirm")
	h.must(201, "POST", "/manager/listings", manager, listingBody(building, "1C"), nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("expected nothing public, got %d", n)
	}
}

// An organization whose authority has not been reviewed cannot occupy an
// apartment's single live-listing slot.
func TestUnreviewedOrganizationCannotHoldAUnit(t *testing.T) {
	h := newHarness(t)
	squatter := h.signup("squatter@example.test", "Unrelated Realty")
	building := h.buildingID(squatter, "101+fictional")
	var auth struct{ ID int64 }
	h.must(201, "POST", "/manager/authorizations", squatter, map[string]any{"building_id": building, "relationship": "owner"}, &auth)
	h.must(403, "POST", "/manager/listings", squatter, listingBody(building, "4B"), nil)
	h.must(204, "POST", fmt.Sprintf("/admin/authorizations/%d/decision", auth.ID), h.admin, map[string]string{"decision": "rejected"}, nil)
	h.must(403, "POST", "/manager/listings", squatter, listingBody(building, "4B"), nil)

	owner := h.signup("owner@example.test", "Fictional Management")
	id := h.approvedListing(owner, "4B")
	h.must(200, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)
}

func (h *harness) report(listingID int64, forwardedFor string) int {
	h.t.Helper()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/listings/%d/reports", h.srv.URL, listingID),
		strings.NewReader(`{"reason":"occupied"}`))
	req.Header.Set("Content-Type", "application/json")
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestReportsAreRateLimitedPerClient(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	var ids []int64
	for _, apt := range []string{"1A", "1B", "1C", "1D", "1E", "1F", "1G"} {
		ids = append(ids, h.approvedListing(manager, apt))
	}
	// Reports that hide nothing (unknown or already withheld listings) do not
	// use up a renter's allowance, so nobody can spend it for them.
	for i := 0; i < 8; i++ {
		if got := h.report(999999, ""); got != 404 {
			t.Fatalf("report on unknown listing: status %d, want 404", got)
		}
	}
	// One client may take down five listings in an hour, not a sixth.
	for i := 0; i < 5; i++ {
		if got := h.report(ids[i], ""); got != 201 {
			t.Fatalf("report %d: status %d, want 201", i+1, got)
		}
	}
	if got := h.report(ids[5], ""); got != 429 {
		t.Fatalf("sixth report: status %d, want 429", got)
	}
	h.must(200, "GET", fmt.Sprintf("/listings/%d", ids[5]), "", nil, nil)
	// The limit never delays a genuine first report from taking effect.
	h.must(404, "GET", fmt.Sprintf("/listings/%d", ids[0]), "", nil, nil)

	// A different renter, forwarded by the web frontend, is not held back.
	if got := h.report(ids[5], "203.0.113.7"); got != 201 {
		t.Fatalf("report from another client: status %d, want 201", got)
	}
	h.must(404, "GET", fmt.Sprintf("/listings/%d", ids[5]), "", nil, nil)
	if n := h.publicCount(); n != 1 {
		t.Fatalf("expected 1 listing left public, got %d", n)
	}
}

func TestLoginAndSignupAreRateLimited(t *testing.T) {
	h := newHarness(t)
	bad := map[string]string{"email": "admin@example.test", "password": "wrong-password"}
	// Ten sign-ins a minute; the harness has already used one for the reviewer.
	for i := 0; i < 9; i++ {
		h.must(401, "POST", "/auth/login", "", bad, nil)
	}
	h.must(429, "POST", "/auth/login", "", bad, nil)
	// The right password does not get through a spent allowance either.
	h.must(429, "POST", "/auth/login", "", map[string]string{"email": "admin@example.test", "password": "admin-password"}, nil)

	for i := 0; i < 10; i++ {
		h.must(400, "POST", "/auth/signup", "", map[string]string{"email": "not-an-email"}, nil)
	}
	h.must(429, "POST", "/auth/signup", "", map[string]string{"email": "not-an-email"}, nil)
}

// A caller on the public internet cannot choose the address it is limited
// by; only the web frontend or a proxy on a private network is believed.
func TestClientAddressCannotBeForgedFromOutside(t *testing.T) {
	e := (&Server{}).Routes()
	cases := []struct{ peer, forwarded, want string }{
		{"198.51.100.9:4000", "203.0.113.7", "198.51.100.9"},
		{"198.51.100.9:4000", "", "198.51.100.9"},
		{"127.0.0.1:4000", "203.0.113.7", "203.0.113.7"},
		{"10.0.0.5:4000", "192.0.2.1, 203.0.113.7", "203.0.113.7"},
		{"127.0.0.1:4000", "", "127.0.0.1"},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = c.peer
		if c.forwarded != "" {
			req.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := e.IPExtractor(req); got != c.want {
			t.Errorf("peer %s forwarding %q: client = %s, want %s", c.peer, c.forwarded, got, c.want)
		}
	}
}

func TestReconfirmLinkExpiresAndDiesWithTheListing(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	linkPath := fmt.Sprintf("/manager/listings/%d/reconfirm-link", id)
	confirm := map[string]string{"action": "confirm"}

	var link struct{ Token string }
	h.must(201, "POST", linkPath, manager, nil, &link)
	issued := h.now
	h.now = issued.Add(reconfirmLinkLifetime - time.Second)
	h.must(200, "POST", "/reconfirm/"+link.Token, "", confirm, nil)
	h.must(200, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)

	// Past its lifetime the link no longer works, and cannot republish.
	h.now = issued.Add(reconfirmLinkLifetime)
	h.must(404, "GET", "/reconfirm/"+link.Token, "", nil, nil)
	h.now = h.now.Add(72 * time.Hour)
	h.must(404, "POST", "/reconfirm/"+link.Token, "", confirm, nil)
	h.must(404, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)

	// A withdrawn listing's link is dead and no new one can be issued.
	// (The manager's own session ran out with the clock, so they sign in again.)
	manager = h.login("m@example.test", "manager-password")
	h.must(201, "POST", linkPath, manager, nil, &link)
	h.must(200, "GET", "/reconfirm/"+link.Token, "", nil, nil)
	h.must(204, "POST", fmt.Sprintf("/manager/listings/%d/status", id), manager, map[string]string{"action": "withdrawn"}, nil)
	h.must(404, "GET", "/reconfirm/"+link.Token, "", nil, nil)
	h.must(404, "POST", "/reconfirm/"+link.Token, "", confirm, nil)
	h.must(409, "POST", linkPath, manager, nil, nil)
}

func (h *harness) search(query string) []string {
	h.t.Helper()
	var out struct {
		Listings []struct {
			Apartment        string
			MonthlyRentCents int64 `json:"monthly_rent_cents"`
		}
	}
	h.must(200, "GET", "/listings?"+query, "", nil, &out)
	apartments := make([]string, 0, len(out.Listings))
	for _, l := range out.Listings {
		apartments = append(apartments, l.Apartment)
	}
	return apartments
}

func TestSearchParameters(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	// 101 Fictional Avenue: a studio and a two-bedroom. 18 Sample Court: a one-bedroom.
	h.approvedListingIn(manager, "101+fictional", "S1", map[string]any{"bedrooms": 0, "monthly_rent_cents": 180000, "security_deposit_cents": 0})
	h.now = h.now.Add(time.Minute)
	h.approvedListingIn(manager, "101+fictional", "T2", map[string]any{"bedrooms": 2, "monthly_rent_cents": 300000, "security_deposit_cents": 0})
	h.now = h.now.Add(time.Minute)
	h.approvedListingIn(manager, "18+sample", "O1", map[string]any{"bedrooms": 1, "monthly_rent_cents": 220050, "security_deposit_cents": 0})
	// A reserved apartment matches most of the queries below and must never appear.
	hidden := h.approvedListingIn(manager, "18+sample", "HIDDEN", map[string]any{"bedrooms": 1, "monthly_rent_cents": 150000, "security_deposit_cents": 0})
	h.must(204, "POST", fmt.Sprintf("/manager/listings/%d/status", hidden), manager, map[string]string{"action": "reserved"}, nil)

	cases := []struct{ query, want string }{
		{"", "O1 T2 S1"}, // most recently confirmed first
		{"sort=rent_asc", "S1 O1 T2"},
		{"sort=rent_desc", "T2 O1 S1"},
		{"sort=nonsense", "O1 T2 S1"},
		{"q=FICTIONAL", "T2 S1"},
		{"q=sample+court", "O1"},
		{"q=brooklyn", "O1 T2 S1"},
		{"q=nowhere", ""},
		{"q=%25", ""},
		{"borough=Brooklyn", "O1 T2 S1"},
		{"borough=kings", "O1 T2 S1"},
		{"borough=Queens", ""},
		{"borough=Atlantis", "O1 T2 S1"}, // an unknown borough is ignored, not matched
		{"bedrooms=0", "S1"},
		{"bedrooms=1", "O1"},
		{"bedrooms=abc", "O1 T2 S1"},
		{"min_bedrooms=1", "O1 T2"},
		{"min_bedrooms=2&bedrooms=1", ""},
		{"max_rent=1800", "S1"},
		{"max_rent=2200", "S1"}, // $2,200.50 is over a $2,200 budget
		{"max_rent=2201&sort=rent_asc", "S1 O1"},
		{"max_rent=1799", ""},
		{"max_rent=-5", "O1 T2 S1"},
		{"max_rent=abc", "O1 T2 S1"},
		{"max_rent=9223372036854775807", "O1 T2 S1"},
		{"q=sample&bedrooms=1&max_rent=3000&borough=bk", "O1"},
	}
	for _, c := range cases {
		if got := strings.Join(h.search(c.query), " "); got != c.want {
			t.Errorf("search %q = %q, want %q", c.query, got, c.want)
		}
	}
}

func TestHistoryTablesAreAppendOnly(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	ctx := context.Background()
	pool := h.server.Pool

	for _, stmt := range []string{
		`UPDATE verification_events SET outcome = 'passed'`,
		`DELETE FROM verification_events`,
		`UPDATE listing_events SET detail = ''`,
		`DELETE FROM listing_events`,
		`UPDATE authorization_events SET status = 'approved'`,
		`DELETE FROM authorization_events`,
		`TRUNCATE verification_events`,
		`TRUNCATE listing_events`,
		`TRUNCATE authorization_events`,
	} {
		if _, err := pool.Exec(ctx, stmt); err == nil {
			t.Errorf("%q succeeded; history must be append-only", stmt)
		}
	}

	// Every authorization decision is kept, not only the latest.
	var authID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM property_authorizations LIMIT 1`).Scan(&authID); err != nil {
		t.Fatal(err)
	}
	decision := fmt.Sprintf("/admin/authorizations/%d/decision", authID)
	h.must(204, "POST", decision, h.admin, map[string]string{"decision": "revoked", "note": "Owner withdrew consent."}, nil)
	h.must(404, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)
	h.must(204, "POST", decision, h.admin, map[string]string{"decision": "approved"}, nil)
	h.must(404, "POST", "/admin/authorizations/999999/decision", h.admin, map[string]string{"decision": "approved"}, nil)
	var history string
	if err := pool.QueryRow(ctx, `SELECT string_agg(status, ',' ORDER BY id) FROM authorization_events WHERE authorization_id = $1`, authID).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != "approved,revoked,approved" {
		t.Fatalf("authorization history = %q", history)
	}
}
