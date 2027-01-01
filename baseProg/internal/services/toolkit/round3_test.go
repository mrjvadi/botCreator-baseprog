package toolkit

import (
	"math"
	"testing"
)

// Round 3 (checkpoint 106): a leading + is a country-code
// marker for mobile only; national code, card and postal code
// reject it, while declared separators, the int64 boundary and
// extra-letter rejection keep working.
func TestRound3LeadingPlusMobileOnly(t *testing.T) {
	if ValidNationalCode("+0499370899") {
		t.Fatal("national code with leading + accepted")
	}
	if ValidCard("+6037991234567893") {
		t.Fatal("card with leading + accepted")
	}
	if ValidPostalCode("+1234567890") {
		t.Fatal("postal code with leading + accepted")
	}
	// Mobile keeps the +98 contract forms.
	for _, v := range []string{"+989123456789", "+98 912 345 6789", "+98-912-345-6789", "09123456789"} {
		if normalized, ok := NormalizeMobile(v); !ok || normalized != "+989123456789" {
			t.Fatalf("NormalizeMobile(%q) = %q,%v", v, normalized, ok)
		}
	}
	// Declared separators still work for the other kinds.
	if !ValidNationalCode("0499 370 899") || !ValidNationalCode("0499-370-899") {
		t.Fatal("national code with separators rejected")
	}
	if !ValidPostalCode("12345 67890") || !ValidPostalCode("12345-67890") {
		t.Fatal("postal code with separators rejected")
	}
	if ValidCard("6037 9912 3456 7893x") || ValidNationalCode("0499370899x") ||
		ValidPostalCode("1234567890x") {
		t.Fatal("extra letter accepted")
	}
	if _, ok := NormalizeMobile("+989123456789x"); ok {
		t.Fatal("mobile with extra letter accepted")
	}
	// int64 boundary behavior is unchanged.
	if words, ok := NumberToWords(math.MinInt64); ok || words != "" {
		t.Fatalf("NumberToWords(MinInt64) = %q,%v want out of range", words, ok)
	}
	if words, ok := NumberToWords(-999999999999999999); !ok || words == "" {
		t.Fatalf("largest in-range negative = %q,%v", words, ok)
	}
}
