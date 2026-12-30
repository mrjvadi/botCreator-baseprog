package currency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Trimmed to the fields fetchAll actually reads, shaped exactly like a
// real cryptocurrency/listings/latest response captured live during
// development (id/name/tags/etc. stripped — irrelevant to parsing).
const coinmarketcapSample = `{
	"status": {"error_code": 0, "error_message": null},
	"data": [
		{"slug": "bitcoin", "quote": {"USD": {"price": 76769.5041071239, "last_updated": "2026-09-13T13:47:00.000Z"}}},
		{"slug": "ethereum", "quote": {"USD": {"price": 2476.4009578847185, "last_updated": "2026-09-13T13:46:00.000Z"}}},
		{"slug": "", "quote": {"USD": {"price": 1.0, "last_updated": "2026-09-13T13:46:00.000Z"}}},
		{"slug": "some-delisted-coin", "quote": {"USD": {"price": 0, "last_updated": "2026-09-13T13:46:00.000Z"}}}
	]
}`

func TestCoinmarketcapFetchAll(t *testing.T) {
	t.Run("parses slug/price/timestamp and skips empty-slug/zero-price entries", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got := r.Header.Get("X-CMC_PRO_API_KEY"); got != "test-key" {
				t.Errorf("expected API key header \"test-key\", got %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(coinmarketcapSample))
		}))
		defer srv.Close()

		c := &coinmarketcapClient{url: srv.URL, apiKey: "test-key", http: srv.Client()}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("expected exactly 2 quotes (empty slug and zero price filtered out), got %d: %+v", len(got), got)
		}

		btc, ok := got["coinmarketcap_bitcoin"]
		if !ok {
			t.Fatal("expected coinmarketcap_bitcoin in result")
		}
		if btc.Price != 76769.5041071239 {
			t.Errorf("price = %v, want 76769.5041071239", btc.Price)
		}
		if btc.Currency != "USD" {
			t.Errorf("currency = %q, want USD", btc.Currency)
		}
		if btc.UpdatedAt != "2026-09-13 13:47:00" {
			t.Errorf("UpdatedAt = %q, want 2026-09-13 13:47:00", btc.UpdatedAt)
		}

		if _, ok := got["coinmarketcap_ethereum"]; !ok {
			t.Error("expected coinmarketcap_ethereum in result")
		}
	})

	t.Run("surfaces the API's own error envelope instead of an empty result", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"status": {"error_code": 1002, "error_message": "API key missing."}, "data": []}`))
		}))
		defer srv.Close()

		c := &coinmarketcapClient{url: srv.URL, apiKey: "", http: srv.Client()}
		_, err := c.fetchAll(context.Background())
		if err == nil {
			t.Fatal("expected an error for a non-zero error_code")
		}
		if !strings.Contains(err.Error(), "API key missing") {
			t.Errorf("error = %v, want it to include the API's own error_message", err)
		}
	})

	t.Run("non-200 status is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()

		c := &coinmarketcapClient{url: srv.URL, apiKey: "bad-key", http: srv.Client()}
		if _, err := c.fetchAll(context.Background()); err == nil {
			t.Fatal("expected an error for a 401 response")
		}
	})
}

func TestCoinmarketcapTimestamp(t *testing.T) {
	if got := coinmarketcapTimestamp("2026-09-13T13:47:00.000Z"); got != "2026-09-13 13:47:00" {
		t.Errorf("coinmarketcapTimestamp = %q, want 2026-09-13 13:47:00", got)
	}
	if got := coinmarketcapTimestamp("not a timestamp"); got != "" {
		t.Errorf("coinmarketcapTimestamp(malformed) = %q, want empty string", got)
	}
}
