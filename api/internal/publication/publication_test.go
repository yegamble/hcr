package publication

import (
	"slices"
	"testing"
	"time"
)

var now = time.Date(2026, 11, 29, 10, 15, 0, 0, time.UTC)

func eligibleFacts() Facts {
	claims := map[Claim]string{}
	for _, c := range RequiredClaims {
		claims[c] = OutcomePassed
	}
	return Facts{
		Status:                  StatusApproved,
		AuthorizationStatus:     AuthorizationApproved,
		Claims:                  claims,
		AvailabilityConfirmedAt: now.Add(-time.Hour),
	}
}

func TestEligibleWhenEveryCheckHolds(t *testing.T) {
	if got := Evaluate(eligibleFacts(), now, DefaultConfirmationWindow); len(got) != 0 {
		t.Fatalf("expected no reasons, got %v", got)
	}
}

func TestEachMissingCheckWithholdsTheListing(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Facts)
		want   Reason
	}{
		{"pending review", func(f *Facts) { f.Status = "pending_review" }, ReasonNotApproved},
		{"reserved", func(f *Facts) { f.Status = "reserved" }, ReasonNotApproved},
		{"leased", func(f *Facts) { f.Status = "leased" }, ReasonNotApproved},
		{"withdrawn", func(f *Facts) { f.Status = "withdrawn" }, ReasonNotApproved},
		{"no authorization", func(f *Facts) { f.AuthorizationStatus = "none" }, ReasonAuthorizationInvalid},
		{"pending authorization", func(f *Facts) { f.AuthorizationStatus = "pending" }, ReasonAuthorizationInvalid},
		{"revoked authorization", func(f *Facts) { f.AuthorizationStatus = "revoked" }, ReasonAuthorizationInvalid},
		{"expired confirmation", func(f *Facts) { f.AvailabilityConfirmedAt = now.Add(-49 * time.Hour) }, ReasonConfirmationExpired},
		{"confirmation exactly at expiry", func(f *Facts) { f.AvailabilityConfirmedAt = now.Add(-DefaultConfirmationWindow) }, ReasonConfirmationExpired},
		{"confirmation in the future", func(f *Facts) { f.AvailabilityConfirmedAt = now.Add(time.Minute) }, ReasonConfirmationExpired},
		{"zero confirmation", func(f *Facts) { f.AvailabilityConfirmedAt = time.Time{} }, ReasonConfirmationExpired},
		{"open dispute", func(f *Facts) { f.OpenDisputes = 1 }, ReasonOpenDispute},
	}
	for _, c := range RequiredClaims {
		cases = append(cases,
			struct {
				name   string
				mutate func(*Facts)
				want   Reason
			}{"unreviewed " + string(c), func(f *Facts) { delete(f.Claims, c) }, ReasonClaim(c)},
			struct {
				name   string
				mutate func(*Facts)
				want   Reason
			}{"failed " + string(c), func(f *Facts) { f.Claims[c] = OutcomeFailed }, ReasonClaim(c)},
		)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := eligibleFacts()
			tc.mutate(&f)
			got := Evaluate(f, now, DefaultConfirmationWindow)
			if !slices.Equal(got, []Reason{tc.want}) {
				t.Fatalf("got %v, want only %v", got, tc.want)
			}
			if Eligible(f, now, DefaultConfirmationWindow) {
				t.Fatal("listing must not be eligible")
			}
		})
	}
}

func TestConfirmationJustInsideWindowIsEligible(t *testing.T) {
	f := eligibleFacts()
	f.AvailabilityConfirmedAt = now.Add(-DefaultConfirmationWindow + time.Second)
	if !Eligible(f, now, DefaultConfirmationWindow) {
		t.Fatal("confirmation inside the window should be eligible")
	}
}

func TestNilClaimsAreTreatedAsUnreviewed(t *testing.T) {
	f := eligibleFacts()
	f.Claims = nil
	if got := Evaluate(f, now, DefaultConfirmationWindow); len(got) != len(RequiredClaims) {
		t.Fatalf("expected one reason per required claim, got %v", got)
	}
}
