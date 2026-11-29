package listingrules

import (
	"strings"
	"testing"
)

func valid() Submission {
	return Submission{
		Bedrooms: 1, BathroomsHalf: 2, MonthlyRentCents: 240000,
		ApplicationFeeCents: 2000, SecurityDepositCents: 240000,
		Description:  "Sunny one bedroom, third floor walk-up, heat included.",
		ContactEmail: "leasing@example.test",
	}
}

func TestValidSubmissionPasses(t *testing.T) {
	if got := Validate(valid()); len(got) != 0 {
		t.Fatalf("unexpected problems: %v", got)
	}
}

func TestFeeLimits(t *testing.T) {
	s := valid()
	s.ApplicationFeeCents = 2001
	s.SecurityDepositCents = s.MonthlyRentCents + 1
	got := strings.Join(Validate(s), "|")
	if !strings.Contains(got, "Application fee") || !strings.Contains(got, "Security deposit") {
		t.Fatalf("expected both fee problems, got %q", got)
	}
}

func TestDiscriminatoryWordingIsBlocked(t *testing.T) {
	for _, text := range []string{
		"Great unit. No vouchers.",
		"NO SECTION 8",
		"Programs not accepted",
		"no children please",
		"Professionals only",
		"Applicants must be employed",
		"Ideal for a single professional",
		"No Section-8",
		"no section_8.",
		"NO S8",
		"no sec. 8",
		"No section eight",
		"We do not accept vouchers",
		"Sorry, we can't take programs",
		"Vouchers are not accepted",
		"no housing assistance",
		"No SSI",
		"no v\u200bouchers",
		"ｎｏ ｖｏｕｃｈｅｒｓ",
		"no   \n vouchers",
		"No babies",
		"Child-free building",
		"Adult building",
		"Not suitable for children",
		"No wheelchairs",
		"No Section8 accepted",
		"No S.8",
		"No housing vouchers",
		"No HCV",
		"no HUD",
		"No government assistance",
		"no cash assistance",
		"No pets or children",
		"No child under 10",
		"Not for families",
		"Employed tenants only",
		"Tenants must have a job",
		"Perfect for a young professional",
		"Working professionals preferred",
		"Quiet adult household only",
		"No disabled tenants",
	} {
		s := valid()
		s.Description = text
		if len(Validate(s)) == 0 {
			t.Errorf("%q should be blocked", text)
		}
	}
}

func TestPropertyDescriptionsAreNotBlocked(t *testing.T) {
	for _, text := range []string{
		"No pets. No smoking in common areas.",
		"Vouchers welcome. Elevator building.",
		"Only two blocks from the Q train.",
		"Fifth-floor walk-up; no wheelchair ramp or elevator.",
		"Section 8 and CityFHEPS vouchers accepted.",
		"Not far from the park. Accepting applications now.",
		"Family-friendly block, close to schools.",
		"Section 8 vouchers welcome.",
		"Wheelchair accessible, no steps.",
		"No disabled parking on the block.",
		"Vouchers welcome. No program fee.",
		"Ideal for a single bedroom use or a home office.",
		"HUD-approved building. HCV holders welcome.",
	} {
		s := valid()
		s.Description = text
		if got := Validate(s); len(got) != 0 {
			t.Errorf("%q should pass, got %v", text, got)
		}
	}
}

func TestOtherFeesCannotHideCappedFees(t *testing.T) {
	for _, text := range []string{"Broker's fee one month", "second application charge $50", "extra deposit $500",
		"Two months security required", "first, last and security", "processing fee $300", "Credit check fee $150",
		"background check $75", "finder's fee", "commission 1 month"} {
		s := valid()
		s.OtherFees = text
		if len(Validate(s)) == 0 {
			t.Errorf("other fees %q should be rejected", text)
		}
	}
	s := valid()
	for _, text := range []string{"Storage locker $40/month, optional", "24-hour doorman and security camera included",
		"Last month of lease free", "Bike room $10/month"} {
		s.OtherFees = text
		if got := Validate(s); len(got) != 0 {
			t.Errorf("ordinary other fee %q rejected: %v", text, got)
		}
	}
	s.OtherFees = "no vouchers"
	if len(Validate(s)) == 0 {
		t.Error("wording screen must cover the other-fees field")
	}
}

func TestNormalizeAddress(t *testing.T) {
	cases := map[string]string{
		"123 East 45th Street":   "123 E 45 ST",
		"123 E. 45 St":           "123 E 45 ST",
		"  10-20  Ocean Parkway": "10 20 OCEAN PKWY",
		"77 Fictional Avenue":    "77 FICTIONAL AVE",
	}
	for in, want := range cases {
		if got := NormalizeAddress(in); got != want {
			t.Errorf("NormalizeAddress(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNormalizeApartment(t *testing.T) {
	for _, in := range []string{"Apt 4-B", "#4B", "unit 4 b", "4B", "APT. 4b"} {
		if got := NormalizeApartment(in); got != "4B" {
			t.Errorf("NormalizeApartment(%q) = %q, want 4B", in, got)
		}
	}
}

func TestNormalizeBorough(t *testing.T) {
	if b, ok := NormalizeBorough("kings"); !ok || b != "Brooklyn" {
		t.Fatalf("got %q %v", b, ok)
	}
	if _, ok := NormalizeBorough("Nassau"); ok {
		t.Fatal("Nassau is not a borough")
	}
}
