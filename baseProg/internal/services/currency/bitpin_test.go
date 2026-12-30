package currency

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBitpinFetchAll(t *testing.T) {
	t.Run("filters to configured symbols and derives currency from the suffix", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[
				{"symbol":"BTC_IRT","price":"6754321000","price_info":{},"timestamp":1789156636.946244},
				{"symbol":"USDT_USDT","price":"1.0002"},
				{"symbol":"SHIB_IRT","price":"12.5"}
			]`))
		}))
		defer srv.Close()

		c := &bitpinClient{url: srv.URL, http: srv.Client(), symbols: bitpinSymbolSet([]string{"BTC_IRT"})}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}
		if len(got) != 1 {
			t.Fatalf("expected exactly 1 quote (unconfigured symbols filtered out), got %d: %+v", len(got), got)
		}
		q, ok := got["bitpin_btc_irt"]
		if !ok {
			t.Fatal("expected bitpin_btc_irt in result")
		}
		if q.Price != 6754321000 {
			t.Errorf("expected price 6754321000, got %v", q.Price)
		}
		if q.Currency != "IRT" {
			t.Errorf("expected currency IRT, got %q", q.Currency)
		}
		if q.UpdatedAt == "" {
			t.Error("expected UpdatedAt to be populated from the ticker's own timestamp field")
		}
	})

	t.Run("USDT-quoted pair is treated as USD-native", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[{"symbol":"BTC_USDT","price":"67543.21"}]`))
		}))
		defer srv.Close()

		c := &bitpinClient{url: srv.URL, http: srv.Client(), symbols: bitpinSymbolSet([]string{"BTC_USDT"})}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}
		q, ok := got["bitpin_btc_usdt"]
		if !ok {
			t.Fatal("expected bitpin_btc_usdt in result")
		}
		if q.Currency != "USD" {
			t.Errorf("expected currency USD, got %q", q.Currency)
		}
	})

	t.Run("unparseable or zero price is skipped", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`[{"symbol":"BTC_IRT","price":"0"},{"symbol":"ETH_IRT","price":"not-a-number"}]`))
		}))
		defer srv.Close()

		c := &bitpinClient{url: srv.URL, http: srv.Client(), symbols: bitpinSymbolSet([]string{"BTC_IRT", "ETH_IRT"})}
		got, err := c.fetchAll(context.Background())
		if err != nil {
			t.Fatalf("fetchAll: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("expected nothing stored, got %+v", got)
		}
	})

	t.Run("non-200 status is an error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv.Close()

		c := &bitpinClient{url: srv.URL, http: srv.Client(), symbols: bitpinSymbolSet([]string{"BTC_IRT"})}
		if _, err := c.fetchAll(context.Background()); err == nil {
			t.Fatal("expected an error for a non-200 status")
		}
	})
}

func TestBitpinFetchAllParsesTimestampExactly(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"symbol":"BTC_IRT","price":"100","timestamp":1700000000}]`))
	}))
	defer srv.Close()

	c := &bitpinClient{url: srv.URL, http: srv.Client(), symbols: bitpinSymbolSet([]string{"BTC_IRT"})}
	got, err := c.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	want := "2023-11-14 22:13:20" // time.Unix(1700000000, 0).UTC()
	if got["bitpin_btc_irt"].UpdatedAt != want {
		t.Errorf("UpdatedAt = %q, want %q", got["bitpin_btc_irt"].UpdatedAt, want)
	}
}

func TestBitpinKeyAndCurrency(t *testing.T) {
	if got := bitpinKey("BTC_IRT"); got != "bitpin_btc_irt" {
		t.Errorf("expected bitpin_btc_irt, got %q", got)
	}
	cases := map[string]string{
		"BTC_IRT":  "IRT",
		"BTC_USDT": "USD",
		"BTC_EUR":  "",
	}
	for symbol, want := range cases {
		if got := bitpinCurrencyForSymbol(symbol); got != want {
			t.Errorf("bitpinCurrencyForSymbol(%q) = %q, want %q", symbol, got, want)
		}
	}
}
