package currency

import "testing"

func TestCurrencyForCountry(t *testing.T) {
	cases := []struct {
		country string
		want    string
		wantOk  bool
	}{
		{"TR", "TRY", true},
		{"tr", "TRY", true}, // case-insensitive
		{" US ", "USD", true},
		{"DE", "EUR", true}, // euro-zone member
		{"IR", "IRR", true},
		{"GB", "GBP", true},
		{"JP", "JPY", true},
		{"ZZ", "", false}, // unrecognized code — never guessed
		{"", "", false},
	}
	for _, tt := range cases {
		got, ok := currencyForCountry(tt.country)
		if got != tt.want || ok != tt.wantOk {
			t.Errorf("currencyForCountry(%q) = %q, %v; want %q, %v", tt.country, got, ok, tt.want, tt.wantOk)
		}
	}
}

func TestResolveCurrencyOrCountry(t *testing.T) {
	t.Run("explicit currency wins over country", func(t *testing.T) {
		got, err := resolveCurrencyOrCountry("EUR", "TR")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "EUR" {
			t.Errorf("expected EUR, got %q", got)
		}
	})

	t.Run("country resolves when currency is empty", func(t *testing.T) {
		got, err := resolveCurrencyOrCountry("", "TR")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "TRY" {
			t.Errorf("expected TRY, got %q", got)
		}
	})

	t.Run("neither given returns empty, not an error", func(t *testing.T) {
		got, err := resolveCurrencyOrCountry("", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "" {
			t.Errorf("expected empty string, got %q", got)
		}
	})

	t.Run("unknown country code is a request error", func(t *testing.T) {
		if _, err := resolveCurrencyOrCountry("", "ZZ"); err == nil {
			t.Fatal("expected an error for an unknown country code")
		}
	})
}
