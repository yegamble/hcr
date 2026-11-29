// Package listingrules validates what an advertiser may submit: explicit fee
// disclosure and a first-pass screen for discriminatory wording. It is a
// product guardrail, not legal advice or a complete compliance check.
package listingrules

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// MaxApplicationFeeCents reflects the New York cap on application fees.
const MaxApplicationFeeCents = 2000

// Submission is the advertiser-controlled part of a listing.
type Submission struct {
	Bedrooms             int32
	BathroomsHalf        int32
	MonthlyRentCents     int64
	TenantBrokerFeeCents int64
	ApplicationFeeCents  int64
	SecurityDepositCents int64
	OtherFees            string
	Description          string
	ContactEmail         string
}

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

const (
	incomeSource = `((section|sec|s) ?(8|eight)|(housing |rental |hcv )?vouchers?|hcv|hud|cityfheps|fheps|hasa|subsid(y|ies)|ssi|(rental|housing|public|government|cash) assistance)`
	refusal      = `(do not|dont|does not|doesnt|will not|wont|cannot|cant|can not|unable to|not)`
)

// Phrases that exclude people rather than describe the apartment. Matching is
// deliberately blunt: a hit blocks submission and the advertiser rewrites.
// Patterns run against screenText output: lower case, single spaces, no
// punctuation.
var discriminatoryPatterns = []*regexp.Regexp{
	regexp.MustCompile(`\bno ` + incomeSource + `\b`),
	// "Programs" alone is too common a word ("no program fee"), so it only
	// counts next to a refusal to accept.
	regexp.MustCompile(`\b` + refusal + ` (accept|accepting|take|taking) (programs?|` + incomeSource + `)\b`),
	regexp.MustCompile(`\b(programs?|` + incomeSource + `) (are |is )?not (accepted|welcome|taken)\b`),
	regexp.MustCompile(`\bno (pets or )?(kids?|child|children|babies|infants|families)\b`),
	regexp.MustCompile(`\bnot for (families|children|kids)\b`),
	regexp.MustCompile(`\b(child|children|kid|kids) free\b`),
	regexp.MustCompile(`\bnot suitable for (children|kids|babies|families)\b`),
	regexp.MustCompile(`\badults? (building|community|household)\b`),
	regexp.MustCompile(`\b(adults?|singles?|couples?|professionals?|students?|christians?|males?|females?)\s+only\b`),
	regexp.MustCompile(`\b(must|should)\s+be\s+(employed|working|a\s+citizen)\b`),
	regexp.MustCompile(`\bmust have (a job|employment)\b`),
	regexp.MustCompile(`\b(employed|working) (tenants?|applicants?|people|persons?|professionals?) (only|preferred)\b`),
	regexp.MustCompile(`\bprofessionals? preferred\b`),
	regexp.MustCompile(`\bcitizens?\s+only\b`),
	// "No wheelchair ramp" describes the building; "no wheelchairs" excludes people.
	// "No disabled parking" describes the block, "no disabled tenants" excludes.
	regexp.MustCompile(`\bno (immigrants|foreigners|wheelchairs|wheelchair users?|disabled (people|persons?|tenants?|applicants?|residents?))\b`),
	regexp.MustCompile(`\b(ideal|perfect|great|best)\s+for\s+(a\s+)?(single|young|mature|christian) (person|people|man|woman|male|female|adult|professional|couple|tenant|occupant)s?\b`),
}

// Fees that have their own field must not be tucked into the free-text one,
// where the caps on them would not apply.
var feeInFreeText = regexp.MustCompile(`\b(brokers?|commission|finders? fee|application|processing (fee|charge)|credit check|background check|deposit|(months?|month s) security|security (required|fee|payment)|key money|first last|last months? rent)\b`)

// screenText reduces text to the form the patterns are written against, so
// spacing, punctuation, full-width or invisible characters cannot split a
// phrase and slip it past the screen.
func screenText(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r == '\'' || r == '\u2019' || unicode.Is(unicode.Cf, r):
			return -1
		case unicode.IsPunct(r) || unicode.IsSymbol(r) || unicode.IsSpace(r):
			return ' '
		}
		return unicode.ToLower(r)
	}, norm.NFKC.String(s))
	return strings.Join(strings.Fields(s), " ")
}

// ScreenWording returns a problem for each excluding phrase found in text
// that will be shown to renters.
func ScreenWording(text string) []string {
	var problems []string
	normalized := screenText(text)
	for _, p := range discriminatoryPatterns {
		if m := p.FindString(normalized); m != "" {
			problems = append(problems, fmt.Sprintf(
				"Remove %q: listings may describe the apartment, not restrict who can apply.", m))
		}
	}
	return problems
}

// Validate returns human-readable problems; an empty slice means acceptable.
func Validate(s Submission) []string {
	var problems []string
	if s.Bedrooms < 0 || s.Bedrooms > 10 {
		problems = append(problems, "Bedrooms must be between 0 (studio) and 10.")
	}
	if s.BathroomsHalf < 1 || s.BathroomsHalf > 20 {
		problems = append(problems, "Bathrooms must be between 0.5 and 10.")
	}
	if s.MonthlyRentCents <= 0 {
		problems = append(problems, "Monthly rent is required.")
	}
	if s.TenantBrokerFeeCents < 0 || s.ApplicationFeeCents < 0 || s.SecurityDepositCents < 0 {
		problems = append(problems, "Fees cannot be negative.")
	}
	if s.ApplicationFeeCents > MaxApplicationFeeCents {
		problems = append(problems, fmt.Sprintf("Application fee cannot exceed $%d.", MaxApplicationFeeCents/100))
	}
	if s.MonthlyRentCents > 0 && s.SecurityDepositCents > s.MonthlyRentCents {
		problems = append(problems, "Security deposit cannot exceed one month's rent.")
	}
	if !emailPattern.MatchString(s.ContactEmail) {
		problems = append(problems, "A contact email is required.")
	}
	if len(s.Description) > 4000 || len(s.OtherFees) > 500 {
		problems = append(problems, "Description or fee notes are too long.")
	}
	if m := feeInFreeText.FindString(screenText(s.OtherFees)); m != "" {
		problems = append(problems, fmt.Sprintf(
			"Broker fees, application and screening fees, and deposits each have their own field and limit. List only other charges here, and leave it blank if there are none (found %q).", m))
	}
	// Screened separately so a phrase cannot be assembled across two fields.
	problems = append(problems, ScreenWording(s.Description)...)
	return append(problems, ScreenWording(s.OtherFees)...)
}

var spaces = regexp.MustCompile(`\s+`)
var nonAddress = regexp.MustCompile(`[^A-Z0-9 ]`)

var streetWords = map[string]string{
	"STREET": "ST", "AVENUE": "AVE", "BOULEVARD": "BLVD", "PLACE": "PL", "ROAD": "RD",
	"DRIVE": "DR", "COURT": "CT", "PARKWAY": "PKWY", "TERRACE": "TER", "LANE": "LN",
	"EAST": "E", "WEST": "W", "NORTH": "N", "SOUTH": "S",
}

var ordinal = regexp.MustCompile(`^(\d+)(ST|ND|RD|TH)$`)

// NormalizeAddress produces the matching key for a street address. Ambiguous
// matches are a human review problem; this only removes formatting noise.
func NormalizeAddress(raw string) string {
	s := nonAddress.ReplaceAllString(strings.ToUpper(raw), " ")
	words := strings.Fields(s)
	for i, w := range words {
		if short, ok := streetWords[w]; ok {
			words[i] = short
		} else if m := ordinal.FindStringSubmatch(w); m != nil {
			words[i] = m[1]
		}
	}
	return strings.Join(words, " ")
}

// NormalizeApartment produces the matching key for an apartment number.
func NormalizeApartment(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	for _, prefix := range []string{"APARTMENT", "APT.", "APT", "UNIT", "#"} {
		s = strings.TrimSpace(strings.TrimPrefix(s, prefix))
	}
	// Only letters and digits identify the unit, so "4B", "4-B", "4.B" and
	// "4 B" are one apartment. A slash between digits is kept: "1/2" is not "12".
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '/' && i > 0 && i+1 < len(s) && isDigit(s[i-1]) && isDigit(s[i+1]):
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// NormalizeBorough maps county and borough spellings onto one name.
func NormalizeBorough(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "MANHATTAN", "NEW YORK", "NY", "MN":
		return "Manhattan", true
	case "BROOKLYN", "KINGS", "BK":
		return "Brooklyn", true
	case "QUEENS", "QN":
		return "Queens", true
	case "BRONX", "THE BRONX", "BX":
		return "Bronx", true
	case "STATEN ISLAND", "RICHMOND", "SI":
		return "Staten Island", true
	}
	return "", false
}
