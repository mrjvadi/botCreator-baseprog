package toolkit

import (
	"math"
	"testing"
)

// Round 2 (checkpoint 104): MinInt64 is an explicit out-of-range
// error, never an empty "negative" with ok=true; extra letters
// are not silently dropped by digit validation.
func TestRound2MinInt64AndStrictDigits(t *testing.T) {
	for _, n := range []int64{math.MinInt64, math.MaxInt64,
		1000000000000000000, -1000000000000000000} {
		if words, ok := NumberToWords(n); ok || words != "" {
			t.Fatalf("NumberToWords(%d) = %q,%v want out of range", n, words, ok)
		}
	}
	if words, ok := NumberToWords(-999999999999999999); !ok || words == "" {
		t.Fatalf("largest in-range negative = %q,%v", words, ok)
	}
	if !ValidNationalCode("0499370899") {
		t.Fatal("valid national code rejected")
	}
	for _, v := range []string{"0499370899x", "x0499370899", "0499370899a", "0499 370 899x"} {
		if ValidNationalCode(v) {
			t.Fatalf("national code with extra letter accepted: %q", v)
		}
	}
	if ValidCard("6037991234567893x") || ValidPostalCode("1234567890x") {
		t.Fatal("card/postal with extra letter accepted")
	}
	if _, ok := NormalizeMobile("09123456789x"); ok {
		t.Fatal("mobile with extra letter accepted")
	}
	// Declared separators still work.
	if _, ok := NormalizeMobile("+98 912 345 6789"); !ok {
		t.Fatal("mobile with separators rejected")
	}
}
