package currency

import "testing"

func TestCategoryForBiquoteKeys(t *testing.T) {
	// A source-priority edit must not be able to reclassify the catalog:
	// the category decides which Redis hash a symbol's quotes live in, and
	// it is read off the symbol's first source. Promoting biquote ahead of
	// tgju once moved oil and every metal into "other".
	for key, want := range map[string]string{
		"biquote_ukoil":  "energy",
		"biquote_usoil":  "energy",
		"biquote_xngusd": "energy",
		"biquote_xcuusd": "metal",
		"biquote_xniusd": "metal",
		"biquote_xznusd": "metal",
		"biquote_xpbusd": "metal",
		"biquote_xauusd": "gold",
	} {
		if got := categoryForKey(key); got != want {
			t.Errorf("categoryForKey(%q) = %q, want %q", key, got, want)
		}
	}
	// The tgju keys these sit in front of must keep their own category,
	// so a symbol lands in the same place whichever source leads.
	for key, want := range map[string]string{"oil_brent": "energy", "base_global_copper": "metal"} {
		if got := categoryForKey(key); got != want {
			t.Errorf("categoryForKey(%q) = %q, want %q — the fallback must agree with the leader", key, got, want)
		}
	}
}
