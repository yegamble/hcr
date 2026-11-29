// Package publication holds the single rule deciding whether a listing may be
// shown to the public. Search, listing pages and any future alert or feed must
// all call Evaluate; nothing else is allowed to decide eligibility.
package publication

import "time"

// Claim is one separately reviewed statement about a listing.
type Claim string

const (
	ClaimUnitIdentity    Claim = "unit_identity"
	ClaimPhysicalVacancy Claim = "physical_vacancy"
	ClaimPossession      Claim = "possession"
	ClaimReadyAvailable  Claim = "ready_available"
	ClaimStabilization   Claim = "stabilization"
)

// RequiredClaims must each have "passed" as their most recent review outcome.
var RequiredClaims = []Claim{
	ClaimUnitIdentity,
	ClaimPhysicalVacancy,
	ClaimPossession,
	ClaimReadyAvailable,
	ClaimStabilization,
}

const (
	OutcomePassed = "passed"
	OutcomeFailed = "failed"

	StatusApproved        = "approved"
	AuthorizationApproved = "approved"
)

// DefaultConfirmationWindow is an operating policy, not a statutory safe harbor.
const DefaultConfirmationWindow = 48 * time.Hour

// Reason is a machine-readable cause for a listing being withheld.
type Reason string

const (
	ReasonNotApproved          Reason = "listing_not_approved"
	ReasonAuthorizationInvalid Reason = "advertiser_authorization_not_valid"
	ReasonConfirmationExpired  Reason = "availability_confirmation_expired"
	ReasonOpenDispute          Reason = "unresolved_dispute"
)

// ReasonClaim reports that a required claim has not passed review.
func ReasonClaim(c Claim) Reason { return Reason("claim_not_passed:" + string(c)) }

// Facts is everything the rule looks at. Callers load it fresh per request.
type Facts struct {
	Status              string
	AuthorizationStatus string
	// Claims maps each claim to its most recent review outcome.
	Claims map[Claim]string
	// AvailabilityConfirmedAt is the advertiser's own last confirmation.
	AvailabilityConfirmedAt time.Time
	OpenDisputes            int64
}

// ExpiresAt is when the current availability confirmation stops counting.
func ExpiresAt(confirmedAt time.Time, window time.Duration) time.Time {
	return confirmedAt.Add(window)
}

// Evaluate returns every reason the listing must be withheld. An empty result
// means it may be published right now; the answer must not be cached.
func Evaluate(f Facts, now time.Time, window time.Duration) []Reason {
	var reasons []Reason
	if f.Status != StatusApproved {
		reasons = append(reasons, ReasonNotApproved)
	}
	if f.AuthorizationStatus != AuthorizationApproved {
		reasons = append(reasons, ReasonAuthorizationInvalid)
	}
	for _, c := range RequiredClaims {
		if f.Claims[c] != OutcomePassed {
			reasons = append(reasons, ReasonClaim(c))
		}
	}
	// A confirmation dated in the future is not evidence of anything.
	if f.AvailabilityConfirmedAt.IsZero() || f.AvailabilityConfirmedAt.After(now) ||
		!now.Before(ExpiresAt(f.AvailabilityConfirmedAt, window)) {
		reasons = append(reasons, ReasonConfirmationExpired)
	}
	if f.OpenDisputes > 0 {
		reasons = append(reasons, ReasonOpenDispute)
	}
	return reasons
}

// Eligible reports whether the listing may be published right now.
func Eligible(f Facts, now time.Time, window time.Duration) bool {
	return len(Evaluate(f, now, window)) == 0
}
