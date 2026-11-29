package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"github.com/yegamble/hcr/api/internal/db"
	"github.com/yegamble/hcr/api/internal/db/dbgen"
	"github.com/yegamble/hcr/api/internal/hcrimport"
	"github.com/yegamble/hcr/api/internal/publication"
)

// These tests need a disposable PostgreSQL database. They wipe its public
// schema, so TEST_DATABASE_URL must never point at real data.
type harness struct {
	t            *testing.T
	srv          *httptest.Server
	server       *Server
	now          time.Time
	admin        string
	lastEvidence int64
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database-backed workflow tests")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, now: time.Date(2026, 11, 29, 10, 15, 0, 0, time.UTC)}
	h.server = &Server{
		Pool: pool, Q: dbgen.New(pool), Now: func() time.Time { return h.now },
		ConfirmationWindow: publication.DefaultConfirmationWindow, EvidenceDir: t.TempDir(),
	}
	h.srv = httptest.NewServer(h.server.Routes())
	t.Cleanup(h.srv.Close)

	if _, err := hcrimport.Import(ctx, pool, []byte("borough,address\nBrooklyn,101 Fictional Avenue\nBrooklyn,18 Sample Court\n"),
		hcrimport.Options{Source: "test", RegistrationYear: 2025, FileName: "t.csv", RetrievedAt: h.now}); err != nil {
		t.Fatal(err)
	}
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin-password"), bcrypt.MinCost)
	if err := h.server.Q.UpsertAdmin(ctx, dbgen.UpsertAdminParams{Email: "admin@example.test", PasswordHash: string(hash)}); err != nil {
		t.Fatal(err)
	}
	h.admin = h.login("admin@example.test", "admin-password")
	return h
}

// call performs a JSON request and decodes the response into out (if non-nil).
func (h *harness) call(method, path, token string, body, out any) int {
	h.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			h.t.Fatal(err)
		}
	}
	req, _ := http.NewRequest(method, h.srv.URL+"/api/v1"+path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			h.t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return resp.StatusCode
}

func (h *harness) must(want int, method, path, token string, body, out any) {
	h.t.Helper()
	if got := h.call(method, path, token, body, out); got != want {
		h.t.Fatalf("%s %s: status %d, want %d", method, path, got, want)
	}
}

func (h *harness) login(email, password string) string {
	h.t.Helper()
	var out struct{ Token string }
	h.must(200, "POST", "/auth/login", "", map[string]string{"email": email, "password": password}, &out)
	return out.Token
}

func (h *harness) signup(email, org string) string {
	h.t.Helper()
	var out struct{ Token string }
	h.must(201, "POST", "/auth/signup", "", map[string]string{
		"email": email, "password": "manager-password", "organization_name": org, "organization_kind": "manager",
	}, &out)
	return out.Token
}

func (h *harness) buildingID(token, q string) int64 {
	h.t.Helper()
	var out struct {
		Buildings []struct{ ID int64 }
	}
	h.must(200, "GET", "/manager/buildings?q="+q, token, nil, &out)
	if len(out.Buildings) != 1 {
		h.t.Fatalf("expected one building for %q, got %d", q, len(out.Buildings))
	}
	return out.Buildings[0].ID
}

func listingBody(buildingID int64, apartment string) map[string]any {
	return map[string]any{
		"building_id": buildingID, "apartment": apartment, "bedrooms": 1, "bathrooms": 1,
		"monthly_rent_cents": 240000, "application_fee_cents": 2000, "security_deposit_cents": 240000,
		"description": "Fictional test apartment.", "contact_email": "leasing@example.test",
		"attest_vacant": true, "attest_possession": true, "attest_ready": true,
	}
}

func (h *harness) publicCount() int {
	h.t.Helper()
	var out struct{ Listings []struct{ ID int64 } }
	h.must(200, "GET", "/listings", "", nil, &out)
	return len(out.Listings)
}

func (h *harness) passAllClaims(listingID int64) {
	h.t.Helper()
	for _, claim := range publication.RequiredClaims {
		h.must(204, "POST", fmt.Sprintf("/admin/listings/%d/claims", listingID), h.admin,
			map[string]string{"claim": string(claim), "outcome": "passed"}, nil)
	}
}

// authorize requests authority for a building and has the admin approve it.
// It is a no-op if the organization already asked.
func (h *harness) authorize(manager, buildingQuery, relationship string) int64 {
	h.t.Helper()
	building := h.buildingID(manager, buildingQuery)
	var auth struct{ ID int64 }
	status := h.call("POST", "/manager/authorizations", manager, map[string]any{"building_id": building, "relationship": relationship}, &auth)
	if status == 201 {
		h.must(204, "POST", fmt.Sprintf("/admin/authorizations/%d/decision", auth.ID), h.admin, map[string]string{"decision": "approved"}, nil)
	} else if status != 409 {
		h.t.Fatalf("authorization request: status %d", status)
	}
	return building
}

// approvedListing walks one listing through authorization, review and approval.
func (h *harness) approvedListing(manager, apartment string) int64 {
	h.t.Helper()
	return h.approvedListingIn(manager, "101+fictional", apartment, nil)
}

func (h *harness) approvedListingIn(manager, buildingQuery, apartment string, overrides map[string]any) int64 {
	h.t.Helper()
	body := listingBody(h.authorize(manager, buildingQuery, "managing_agent"), apartment)
	for k, v := range overrides {
		body[k] = v
	}
	var created struct{ ID int64 }
	h.must(201, "POST", "/manager/listings", manager, body, &created)
	h.upload(manager, created.ID, "stabilization", "rider.pdf", []byte("%PDF-1.4 fictional rider"))
	h.passAllClaims(created.ID)
	h.must(204, "POST", fmt.Sprintf("/admin/listings/%d/decision", created.ID), h.admin, map[string]string{"decision": "approved"}, nil)
	return created.ID
}

func TestListingOnlyBecomesPublicAfterEveryCheck(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	building := h.buildingID(manager, "101+fictional")

	// No authorization requested: submission is refused outright.
	h.must(403, "POST", "/manager/listings", manager, listingBody(building, "4B"), nil)

	var auth struct{ ID int64 }
	h.must(201, "POST", "/manager/authorizations", manager, map[string]any{"building_id": building, "relationship": "managing_agent"}, &auth)
	authDecision := fmt.Sprintf("/admin/authorizations/%d/decision", auth.ID)
	// Requested but not yet reviewed: still refused.
	h.must(403, "POST", "/manager/listings", manager, listingBody(building, "4B"), nil)
	h.must(204, "POST", authDecision, h.admin, map[string]string{"decision": "approved"}, nil)

	// Each attestation is required separately.
	for _, missing := range []string{"attest_vacant", "attest_possession", "attest_ready"} {
		body := listingBody(building, "4B")
		body[missing] = false
		h.must(400, "POST", "/manager/listings", manager, body, nil)
	}

	var created struct{ ID int64 }
	h.must(201, "POST", "/manager/listings", manager, listingBody(building, "Apt 4-B"), &created)
	// The same apartment, written differently, cannot be listed twice.
	h.must(409, "POST", "/manager/listings", manager, listingBody(building, "#4b"), nil)

	decision := fmt.Sprintf("/admin/listings/%d/decision", created.ID)
	public := fmt.Sprintf("/listings/%d", created.ID)
	approve := map[string]string{"decision": "approved"}

	claims := fmt.Sprintf("/admin/listings/%d/claims", created.ID)

	// Unreviewed: approval refused, nothing public.
	h.must(409, "POST", decision, h.admin, approve, nil)
	// "Stabilization documents reviewed" cannot pass with no document on file.
	h.must(409, "POST", claims, h.admin, map[string]string{"claim": "stabilization", "outcome": "passed"}, nil)
	h.upload(manager, created.ID, "stabilization", "rider.pdf", []byte("%PDF-1.4 fictional rider"))
	h.passAllClaims(created.ID)

	// Claims passed but the authorization has since been revoked.
	h.must(204, "POST", authDecision, h.admin, map[string]string{"decision": "revoked"}, nil)
	h.must(409, "POST", decision, h.admin, approve, nil)
	h.must(404, "GET", public, "", nil, nil)
	h.must(204, "POST", authDecision, h.admin, approve, nil)
	// Authorized and reviewed but not yet approved: still not public.
	h.must(404, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("expected 0 public listings before approval, got %d", n)
	}

	h.must(204, "POST", decision, h.admin, approve, nil)
	var got struct {
		Apartment string
		Labels    []string
	}
	h.must(200, "GET", public, "", nil, &got)
	if got.Apartment != "Apt 4-B" || len(got.Labels) != 2 {
		t.Fatalf("unexpected public listing: %+v", got)
	}
	if n := h.publicCount(); n != 1 {
		t.Fatalf("expected 1 public listing, got %d", n)
	}

	// A later failed review of a claim withholds it again.
	h.must(204, "POST", claims, h.admin, map[string]string{"claim": "physical_vacancy", "outcome": "failed"}, nil)
	h.must(404, "GET", public, "", nil, nil)
	h.must(204, "POST", claims, h.admin, map[string]string{"claim": "physical_vacancy", "outcome": "passed"}, nil)
	h.must(200, "GET", public, "", nil, nil)

	// Revoking the advertiser's authorization withholds it too.
	h.must(204, "POST", authDecision, h.admin, map[string]string{"decision": "revoked"}, nil)
	h.must(404, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("expected 0 public listings after revocation, got %d", n)
	}
}

func TestConfirmationExpiresAtServeTimeAndReconfirmRestores(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	id := h.approvedListing(manager, "2A")
	public := fmt.Sprintf("/listings/%d", id)
	h.must(200, "GET", public, "", nil, nil)

	// No background job runs here: expiry is decided when the listing is served.
	h.now = h.now.Add(48 * time.Hour)
	h.must(404, "GET", public, "", nil, nil)
	if n := h.publicCount(); n != 0 {
		t.Fatalf("expired listing still in search (%d)", n)
	}

	// An admin review action must not refresh the advertiser's confirmation.
	h.passAllClaims(id)
	h.must(404, "GET", public, "", nil, nil)

	var link struct{ Token string }
	h.must(201, "POST", fmt.Sprintf("/manager/listings/%d/reconfirm-link", id), manager, nil, &link)
	var view struct {
		Public bool
		Status string
	}
	h.must(200, "GET", "/reconfirm/"+link.Token, "", nil, &view)
	if view.Public {
		t.Fatal("expired listing reported as public")
	}
	h.must(200, "POST", "/reconfirm/"+link.Token, "", map[string]string{"action": "confirm"}, &view)
	if !view.Public {
		t.Fatal("reconfirmed listing should be public")
	}
	h.must(200, "GET", public, "", nil, nil)

	// Issuing a new link invalidates the old one.
	var second struct{ Token string }
	h.must(201, "POST", fmt.Sprintf("/manager/listings/%d/reconfirm-link", id), manager, nil, &second)
	h.must(404, "GET", "/reconfirm/"+link.Token, "", nil, nil)
	h.must(404, "POST", "/reconfirm/not-a-token", "", map[string]string{"action": "confirm"}, nil)

	// Reserved hides it; confirming again restores it; leased is final.
	h.must(200, "POST", "/reconfirm/"+second.Token, "", map[string]string{"action": "reserved"}, nil)
	h.must(404, "GET", public, "", nil, nil)
	h.must(200, "POST", "/reconfirm/"+second.Token, "", map[string]string{"action": "confirm"}, nil)
	h.must(200, "GET", public, "", nil, nil)
	h.must(200, "POST", "/reconfirm/"+second.Token, "", map[string]string{"action": "leased"}, nil)
	h.must(404, "GET", public, "", nil, nil)
	// A leased listing's link is dead: it neither acts nor shows the address.
	h.must(404, "POST", "/reconfirm/"+second.Token, "", map[string]string{"action": "confirm"}, nil)
	h.must(404, "GET", "/reconfirm/"+second.Token, "", nil, nil)
	h.must(409, "POST", fmt.Sprintf("/manager/listings/%d/reconfirm-link", id), manager, nil, nil)
	h.must(404, "GET", public, "", nil, nil)
}

func TestReportSuppressesImmediatelyUntilResolved(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	kept := h.approvedListing(manager, "1A")
	removed := h.approvedListing(manager, "1B")

	disputeID := func(listing int64) int64 {
		var detail struct {
			Disputes []struct {
				ID     int64
				Status string
			}
		}
		h.must(200, "GET", fmt.Sprintf("/admin/listings/%d", listing), h.admin, nil, &detail)
		for _, d := range detail.Disputes {
			if d.Status == "open" {
				return d.ID
			}
		}
		t.Fatalf("no open dispute on listing %d", listing)
		return 0
	}

	for _, id := range []int64{kept, removed} {
		h.must(201, "POST", fmt.Sprintf("/listings/%d/reports", id), "", map[string]string{"reason": "occupied", "detail": "Someone still lives here."}, nil)
		h.must(404, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)
		// A withheld listing cannot be reported again, or probed for.
		h.must(404, "POST", fmt.Sprintf("/listings/%d/reports", id), "", map[string]string{"reason": "occupied"}, nil)
	}
	if n := h.publicCount(); n != 0 {
		t.Fatalf("disputed listings still in search (%d)", n)
	}

	h.must(204, "POST", fmt.Sprintf("/admin/disputes/%d/resolve", disputeID(kept)), h.admin, map[string]string{"outcome": "dismissed"}, nil)
	h.must(200, "GET", fmt.Sprintf("/listings/%d", kept), "", nil, nil)

	upheld := disputeID(removed)
	h.must(204, "POST", fmt.Sprintf("/admin/disputes/%d/resolve", upheld), h.admin, map[string]string{"outcome": "upheld"}, nil)
	h.must(409, "POST", fmt.Sprintf("/admin/disputes/%d/resolve", upheld), h.admin, map[string]string{"outcome": "dismissed"}, nil)
	h.must(404, "GET", fmt.Sprintf("/listings/%d", removed), "", nil, nil)
	// An upheld report withdraws the listing; the advertiser cannot simply reconfirm it back.
	h.must(409, "POST", fmt.Sprintf("/manager/listings/%d/status", removed), manager, map[string]string{"action": "confirm"}, nil)
}

func TestAccessBoundaries(t *testing.T) {
	h := newHarness(t)
	owner := h.signup("owner@example.test", "Fictional Management")
	other := h.signup("other@example.test", "Unrelated Realty")
	id := h.approvedListing(owner, "3C")

	// Role boundaries.
	h.must(401, "GET", "/manager/listings", "", nil, nil)
	h.must(401, "GET", "/admin/queue", "garbage-token", nil, nil)
	h.must(403, "GET", "/admin/queue", owner, nil, nil)
	h.must(403, "POST", fmt.Sprintf("/admin/listings/%d/decision", id), owner, map[string]string{"decision": "approved"}, nil)
	h.must(403, "GET", "/manager/listings", h.admin, nil, nil)

	// Another organization cannot act on, or attach to, this listing.
	h.must(404, "POST", fmt.Sprintf("/manager/listings/%d/status", id), other, map[string]string{"action": "withdrawn"}, nil)
	h.must(404, "POST", fmt.Sprintf("/manager/listings/%d/reconfirm-link", id), other, nil, nil)
	h.must(200, "GET", fmt.Sprintf("/listings/%d", id), "", nil, nil)

	// Private evidence: uploader's organization and admins only.
	evidenceID := h.upload(owner, id, "stabilization", "rider.pdf", []byte("%PDF-1.4 fictional rider"))
	file := fmt.Sprintf("/evidence/%d/file", evidenceID)
	h.must(401, "GET", file, "", nil, nil)
	h.must(404, "GET", file, other, nil, nil)
	h.must(200, "GET", file, owner, nil, nil)
	h.must(200, "GET", file, h.admin, nil, nil)
	if status := h.uploadStatus(other, id, "stabilization", "x.pdf", []byte("%PDF-1.4")); status != 404 {
		t.Fatalf("cross-organization upload: status %d, want 404", status)
	}
	if status := h.uploadStatus(owner, id, "stabilization", "x.html", []byte("<html><script>alert(1)</script>")); status != 415 {
		t.Fatalf("html upload: status %d, want 415", status)
	}

	// The public payload carries no review or evidence fields.
	var raw map[string]any
	h.must(200, "GET", fmt.Sprintf("/listings/%d", id), "", nil, &raw)
	for _, private := range []string{"claims", "withheld_reasons", "authorization_status", "evidence", "open_disputes", "organization_id"} {
		if _, ok := raw[private]; ok {
			t.Errorf("public listing leaks %q", private)
		}
	}

	// Sessions end at logout.
	h.must(204, "POST", "/auth/logout", owner, nil, nil)
	h.must(401, "GET", "/me", owner, nil, nil)
}

func TestSubmissionGuardrails(t *testing.T) {
	h := newHarness(t)
	manager := h.signup("m@example.test", "Fictional Management")
	building := h.authorize(manager, "101+fictional", "owner")

	body := listingBody(building, "5A")
	body["description"] = "Lovely unit. No vouchers."
	h.must(400, "POST", "/manager/listings", manager, body, nil)

	body = listingBody(building, "5A")
	body["application_fee_cents"] = 5000
	h.must(400, "POST", "/manager/listings", manager, body, nil)

	// The apartment number is public: it is a number, not a place for a message.
	for _, apt := range []string{"No kids", "4B <b>", "call 555-0100 now!", "", "#", "123456789012345678901"} {
		h.must(400, "POST", "/manager/listings", manager, listingBody(building, apt), nil)
	}
	// Real apartment numbers are accepted, and punctuation does not make a
	// second listing for the same apartment.
	for _, apt := range []string{"PH-A", "1/2", "#7C", "2nd Floor Rear"} {
		h.must(201, "POST", "/manager/listings", manager, listingBody(building, apt), nil)
	}
	for _, apt := range []string{"7C", "7.C", "7C.", "7/C", "7C/", "apt 7-c", "PH A", "12"} {
		want := 409
		if apt == "12" {
			want = 201 // not the same apartment as 1/2
		}
		h.must(want, "POST", "/manager/listings", manager, listingBody(building, apt), nil)
	}

	// Capped fees cannot be moved into the free-text field.
	body = listingBody(building, "5A")
	body["other_fees"] = "Additional application charge $80"
	h.must(400, "POST", "/manager/listings", manager, body, nil)

	// A broker acting for the owner cannot charge the tenant a broker fee.
	broker := h.signup("broker@example.test", "Fictional Brokerage")
	brokerBuilding := h.authorize(broker, "18+sample", "authorized_broker")
	body = listingBody(brokerBuilding, "2C")
	body["tenant_broker_fee_cents"] = 240000
	h.must(400, "POST", "/manager/listings", broker, body, nil)
	body["tenant_broker_fee_cents"] = 0
	h.must(201, "POST", "/manager/listings", broker, body, nil)

	// The company name is public, so it goes through the wording screen too.
	h.must(400, "POST", "/auth/signup", "", map[string]string{
		"email": "x@example.test", "password": "manager-password", "organization_name": "Adults Only Realty", "organization_kind": "owner",
	}, nil)

	h.must(409, "POST", "/auth/signup", "", map[string]string{
		"email": "M@example.test", "password": "manager-password", "organization_name": "Dup", "organization_kind": "manager",
	}, nil)
	h.must(401, "POST", "/auth/login", "", map[string]string{"email": "m@example.test", "password": "wrong-password"}, nil)
}

func (h *harness) uploadStatus(token string, listingID int64, claim, name string, data []byte) int {
	h.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("claim", claim)
	_ = w.WriteField("listing_id", fmt.Sprint(listingID))
	part, _ := w.CreateFormFile("file", name)
	_, _ = part.Write(data)
	_ = w.Close()
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/manager/evidence", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == 201 {
		var out struct{ ID int64 }
		_ = json.NewDecoder(resp.Body).Decode(&out)
		h.lastEvidence = out.ID
	}
	return resp.StatusCode
}

func (h *harness) upload(token string, listingID int64, claim, name string, data []byte) int64 {
	h.t.Helper()
	if status := h.uploadStatus(token, listingID, claim, name, data); status != 201 {
		h.t.Fatalf("upload: status %d", status)
	}
	return h.lastEvidence
}
