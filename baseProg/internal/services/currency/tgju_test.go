package currency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestFetchAllReReadsKeyCurrencyOnEveryCall is a regression test for a
// real incident: keyCurrency used to be a plain map captured once at
// construction, so a live catalog edit (e.g. correcting a tgju source's
// declared currency) never reached an already-running tgju-fetcher until
// the process restarted — it kept re-deriving the OLD verdict and
// silently mis-scaling a Rial value as if it were already Toman. Now
// it's a function, called fresh every fetchAll, so a change between two
// calls must be picked up on the very next one, with no restart.
func TestFetchAllReReadsKeyCurrencyOnEveryCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"current":{"price_dollar_rl":{"p":"2359750","h":"0","l":"0","d":"0","dp":"0","dt":"","ts":"2026-09-10 00:00:00"}}}`))
	}))
	defer srv.Close()

	live := map[string]string{"price_dollar_rl": "IRT"} // simulates the incident: catalog wrongly declares this tgju source already-Toman
	c := &tgjuClient{url: srv.URL, http: srv.Client(), keyCurrency: func() map[string]string { return live }}

	got, err := c.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	if got["price_dollar_rl"].Price != 2359750 || got["price_dollar_rl"].Currency != "IRT" {
		t.Fatalf("with a mis-declared IRT source, expected the raw value left untouched (2359750 IRT), got %+v", got["price_dollar_rl"])
	}

	// The catalog gets corrected (e.g. via the admin panel) — no restart,
	// just a live map change picked up on the next fetchAll call.
	live = map[string]string{"price_dollar_rl": "IRR"}
	got, err = c.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	if got["price_dollar_rl"].Price != 235975 || got["price_dollar_rl"].Currency != "IRT" {
		t.Fatalf("after the live catalog fix, expected 235975 IRT (2359750 ÷ 10), got %+v", got["price_dollar_rl"])
	}
}

func TestParseNumber(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		want   float64
		wantOk bool
	}{
		{"thousands separators", "1,877,000", 1877000, true},
		{"decimal", "4,192.58", 4192.58, true},
		{"persian digits", "۱۲۳", 123, true},
		{"empty", "", 0, false},
		{"dash", "-", 0, false},
		{"null literal", "null", 0, false},
		{"malformed", "abc", 0, false},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseNumber(tt.in)
			if got != tt.want || ok != tt.wantOk {
				t.Errorf("parseNumber(%q) = %v, %v; want %v, %v", tt.in, got, ok, tt.want, tt.wantOk)
			}
		})
	}
}

func TestNormalizeRialToToman(t *testing.T) {
	t.Run("IRR quote is divided by 10 and retagged IRT", func(t *testing.T) {
		q := Quote{Price: 1000, High: 1100, Low: 900, Change: 50, ChangePct: 5, Currency: "IRR"}
		normalizeRialToToman(&q)
		if q.Price != 100 || q.High != 110 || q.Low != 90 || q.Change != 5 || q.Currency != "IRT" {
			t.Errorf("unexpected result: %+v", q)
		}
		if q.ChangePct != 5 {
			t.Errorf("ChangePct should be untouched (it's a percentage): got %v", q.ChangePct)
		}
	})

	t.Run("non-IRR quote is left untouched", func(t *testing.T) {
		q := Quote{Price: 65000, Currency: "USD"}
		normalizeRialToToman(&q)
		if q.Price != 65000 || q.Currency != "USD" {
			t.Errorf("expected no change, got %+v", q)
		}
	})

	t.Run("empty currency is left untouched", func(t *testing.T) {
		q := Quote{Price: 100, Currency: ""}
		normalizeRialToToman(&q)
		if q.Price != 100 || q.Currency != "" {
			t.Errorf("expected no change, got %+v", q)
		}
	})
}

func TestFetchAll(t *testing.T) {
	t.Run("valid and invalid items", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"current":{
				"price_dollar_rl":{"p":"1,877,000","h":"1,892,200","l":"1,876,800","d":"51,800","dp":"2.76","dt":"low","ts":"2026-08-05 17:22:17"},
				"crypto-bitcoin":{"p":"65000","h":"66000","l":"64000","d":"500","dp":"0.77","dt":"high","ts":"2026-08-05 17:22:17"},
				"skipped_key":{"p":"-","h":"-","l":"-","d":"0","dp":"0","dt":"","ts":""}
			}}`))
		}))
		defer srv.Close()

		c := &tgjuClient{url: srv.URL, http: srv.Client()}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}
		// "price_" prefix keys are Rial-native (see currencyForKey), and
		// every Iranian-market price this service stores normalizes to
		// Toman at ingestion (normalizeRialToToman) — the raw Rial value
		// off the wire (1,877,000) is halved by 10, not returned as-is.
		q, ok := got["price_dollar_rl"]
		if !ok {
			t.Fatal("expected price_dollar_rl in result")
		}
		if q.Price != 187700 || q.High != 189220 || q.Low != 187680 || q.Change != 5180 || q.ChangePct != 2.76 {
			t.Errorf("unexpected quote (want Rial values ÷10, ChangePct untouched): %+v", q)
		}
		if q.Currency != "IRT" {
			t.Errorf("expected currency IRT, got %q", q.Currency)
		}
		// "crypto-" prefix keys (no "-irr" suffix) are already USD-scale —
		// normalizeRialToToman must leave them untouched.
		btc, ok := got["crypto-bitcoin"]
		if !ok {
			t.Fatal("expected crypto-bitcoin in result")
		}
		if btc.Price != 65000 || btc.Currency != "USD" {
			t.Errorf("expected crypto-bitcoin untouched at 65000 USD, got %+v", btc)
		}
		if _, ok := got["skipped_key"]; ok {
			t.Fatal("skipped_key should have been excluded (unparseable price)")
		}
	})

	t.Run("non-200 status", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer srv.Close()

		c := &tgjuClient{url: srv.URL, http: srv.Client()}
		if _, err := c.fetchAll(context.Background()); err == nil {
			t.Fatal("expected an error for non-200 status")
		}
	})
}
