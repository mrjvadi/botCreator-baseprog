package chart

import "testing"

func TestVariantKey(t *testing.T) {
	// The bare symbol is the identity every existing caller (stats,
	// invalidate, the warm set) already refers to a symbol by — it must
	// keep meaning exactly this and nothing else.
	bare := variant{symbol: "gold18"}
	if got := bare.key(); got != "gold18" {
		t.Errorf("bare key = %q, want gold18", got)
	}

	// Currency, lang and title must each be able to distinguish an entry
	// on their own — a request differing in only one of them must not
	// collide with the bare/default entry or with each other.
	keys := map[string]variant{
		"gold18|USD|||":                 {symbol: "gold18", currency: "USD"},
		"gold18||en||":                  {symbol: "gold18", lang: "en"},
		"gold18|||18K Gold|":            {symbol: "gold18", title: "18K Gold"},
		"gold18|USD|en||":               {symbol: "gold18", currency: "USD", lang: "en"},
		"gold18|USD|en|18K Gold (USD)|": {symbol: "gold18", currency: "USD", lang: "en", title: "18K Gold (USD)"},
	}
	seen := make(map[string]bool)
	for want, v := range keys {
		got := v.key()
		if got != want {
			t.Errorf("key() = %q, want %q", got, want)
		}
		if seen[got] {
			t.Errorf("duplicate key %q", got)
		}
		seen[got] = true
	}
}

// TestVariantTitleNeverCollapsesToTheDefault is the guard on the bug a
// naive key()/isDefault() would have: a request naming only a title, with
// currency and lang both left empty, could otherwise key on the bare
// symbol — the same slot the shared, always-warm default card lives in —
// and silently overwrite it with whichever caller's title rendered last.
func TestVariantTitleNeverCollapsesToTheDefault(t *testing.T) {
	bare := variant{symbol: "gold18"}
	titled := variant{symbol: "gold18", title: "Eighteen Karat Gold"}

	if titled.key() == bare.key() {
		t.Fatalf("a title-only variant collapsed onto the bare symbol's key: %q", titled.key())
	}
	if titled.isDefault() {
		t.Error("a variant carrying a title must never be treated as the default — it would be eligible for the background warm set and could pollute the push-fed cache")
	}
	if !bare.isDefault() {
		t.Error("the bare variant must still be the default")
	}
}
