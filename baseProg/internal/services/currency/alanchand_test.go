package currency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// realAlanchandPage is a trimmed real capture of alanchand.com/gold-price
// (fetched live while writing this agent) — just the two ld+json blocks
// that matter for parsing: an irrelevant one (WebPage) that must be
// skipped, and the real ItemList with two representative items (one
// IRR, one USD).
const realAlanchandPage = `<!DOCTYPE html><html><head>
<script type="application/ld+json">{"@context":"https://schema.org","@type":"WebPage","name":"قیمت لحظه‌ای طلا و سکه در بازار امروز"}</script>
<script type="application/ld+json">{"@context":"https://schema.org","@type":"ItemList","name":"قیمت لحظه‌ای طلا و سکه در بازار امروز","numberOfItems":3,"itemListElement":[
{"@type":"ListItem","position":1,"item":{"@type":"Product","name":"گرم طلای 18 عیار","url":"https://alanchand.com/gold-price/18ayar","offers":{"@type":"Offer","price":"244124800","priceCurrency":"IRR","priceValidUntil":"2026-09-12T06:00:09+03:30"}}},
{"@type":"ListItem","position":2,"item":{"@type":"Product","name":"انس طلا","url":"https://alanchand.com/gold-price/usd_xau","offers":{"@type":"Offer","price":"4348.32","priceCurrency":"USD","priceValidUntil":"2026-09-12T06:00:09+03:30"}}},
{"@type":"ListItem","position":3,"item":{"@type":"Product","name":"زیرصفر","url":"https://alanchand.com/gold-price/zero","offers":{"@type":"Offer","price":"0","priceCurrency":"IRR","priceValidUntil":"2026-09-12T06:00:09+03:30"}}}
]}</script>
</head><body></body></html>`

func TestAlanchandFetchAll(t *testing.T) {
	t.Run("parses the real ItemList block, converts Rial to Toman, leaves USD alone", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(realAlanchandPage))
		}))
		defer srv.Close()

		c := &alanchandClient{url: srv.URL, http: srv.Client()}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}

		gold, ok := got["alanchand_18ayar"]
		if !ok {
			t.Fatal("expected alanchand_18ayar in result")
		}
		if gold.Price != 24412480 || gold.Currency != "IRT" {
			t.Errorf("expected 24412480 IRT (244124800 Rial ÷ 10), got %v %s", gold.Price, gold.Currency)
		}
		if gold.UpdatedAt == "2026-09-12 06:00:09" {
			t.Errorf("expiry horizon must not be stamped as price time, got %q", gold.UpdatedAt)
		}

		ounce, ok := got["alanchand_usd_xau"]
		if !ok {
			t.Fatal("expected alanchand_usd_xau in result")
		}
		if ounce.Price != 4348.32 || ounce.Currency != "USD" {
			t.Errorf("expected 4348.32 USD untouched, got %v %s", ounce.Price, ounce.Currency)
		}

		if _, ok := got["alanchand_zero"]; ok {
			t.Error("expected a zero-price item to be skipped")
		}
	})

	t.Run("no ItemList block is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(`<html><script type="application/ld+json">{"@type":"WebPage"}</script></html>`))
		}))
		defer srv.Close()

		c := &alanchandClient{url: srv.URL, http: srv.Client()}
		if _, err := c.fetchAll(context.Background()); err == nil {
			t.Fatal("expected an error when no ItemList block is present")
		}
	})

	t.Run("non-200 status is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		c := &alanchandClient{url: srv.URL, http: srv.Client()}
		if _, err := c.fetchAll(context.Background()); err == nil {
			t.Fatal("expected an error for a non-200 status")
		}
	})
}

func TestAlanchandSlug(t *testing.T) {
	cases := map[string]string{
		"https://alanchand.com/gold-price/18ayar":  "18ayar",
		"https://alanchand.com/gold-price/sekkeh/": "sekkeh",
		"": "",
	}
	for url, want := range cases {
		if got := alanchandSlug(url); got != want {
			t.Errorf("alanchandSlug(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestAlanchandTimestamp(t *testing.T) {
	// priceValidUntil is an expiry horizon, not the price time: a
	// still-valid offer stamps observation time, an expired or
	// malformed one claims no price time (B2-P1-06).
	future := time.Now().Add(time.Hour).Format(time.RFC3339)
	if got := alanchandPriceTimestamp(future); got == "" || got == future[:19] {
		t.Errorf("alanchandPriceTimestamp(valid) = %q, want observation time", got)
	}
	past := time.Now().Add(-time.Hour).Format(time.RFC3339)
	if got := alanchandPriceTimestamp(past); got != "" {
		t.Errorf("alanchandPriceTimestamp(expired) = %q, want empty", got)
	}
	if got := alanchandPriceTimestamp("not a timestamp"); got != "" {
		t.Errorf("alanchandPriceTimestamp(malformed) = %q, want empty", got)
	}
}
