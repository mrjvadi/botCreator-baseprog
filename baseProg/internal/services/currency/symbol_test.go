package currency

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"baseprog/internal/core"
)

// testBTCRecord mirrors what a real "bitcoin" catalog entry looks like:
// one USD-native source (tgju) and two Toman-native ones (wallex,
// tabdeal) — the exact "mixed native currencies under one symbol" case
// conversion exists for.
func testBTCRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:    "btc",
		Aliases:   []SymbolAlias{{Language: "fa", Labels: []string{"بیت‌کوین"}}},
		Aggregate: "average",
		Sources: []SymbolSource{
			{Source: "tgju", Key: "crypto-bitcoin", Currency: "USD"},
			{Source: "wallex", Key: "wallex_btctmn", Currency: "IRT"},
			{Source: "tabdeal", Key: "tabdeal_btcirt", Currency: "IRT"},
		},
	}
}

// testUSDRecord is what every world-currency symbol looks like: one
// Toman-native tgju source (tgju's raw Rial value, normalized at
// ingestion — see tgju.go's normalizeRialToToman) — this doubles as the
// exchange-rate source convert.go's rateToIRT reads for any USD
// conversion.
func testUSDRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:  "usd",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"دلار آمریکا"}}},
		Sources: []SymbolSource{
			{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"},
		},
	}
}

func testServiceWithRecords(t *testing.T, records ...SymbolRecord) *Service {
	t.Helper()
	svc := &Service{store: newTestStore(t), defaultCurrency: "IRT"}
	idx := newSymbolIndex(records)
	svc.symbolIdx.Store(&idx)
	return svc
}

func TestSymbolsHandlerIncludesAllLabelsForSearch(t *testing.T) {
	rec := SymbolRecord{
		Symbol:  "bitcoin",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"بیت‌کوین"}}, {Language: "en", Labels: []string{"Bitcoin", "BTC"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "crypto-bitcoin"}},
	}
	svc := testServiceWithRecords(t, rec)
	raw, err := svc.symbols(context.Background(), nil)
	if err != nil {
		t.Fatalf("symbols: %v", err)
	}
	var out struct {
		Symbols []struct {
			Symbol string   `json:"symbol"`
			Label  string   `json:"label"`
			Labels []string `json:"labels"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(out.Symbols) != 1 {
		t.Fatalf("expected 1 symbol, got %d", len(out.Symbols))
	}
	s := out.Symbols[0]
	if s.Label != "بیت‌کوین" {
		t.Fatalf("Label = %q, want the fa primary label", s.Label)
	}
	want := map[string]bool{"بیت‌کوین": true, "Bitcoin": true, "BTC": true}
	if len(s.Labels) != len(want) {
		t.Fatalf("Labels = %v, want exactly %v", s.Labels, want)
	}
	for _, l := range s.Labels {
		if !want[l] {
			t.Errorf("unexpected label %q", l)
		}
	}
}

func TestSymbolIndexFind(t *testing.T) {
	idx := newSymbolIndex([]SymbolRecord{testBTCRecord()})
	want, ok := idx.find("BTC")
	if !ok || want.Symbol != "btc" {
		t.Fatalf("find(\"BTC\") = %+v, %v", want, ok)
	}
	got, ok := idx.find("btc")
	if !ok || got.Symbol != "btc" {
		t.Fatalf("find(\"btc\") should be case-insensitive, got %+v, %v", got, ok)
	}
	if _, ok := idx.find("nope"); ok {
		t.Fatal("find(\"nope\") should not be found")
	}
}

func symbolResponse(t *testing.T, svc *Service, body string) map[string]any {
	t.Helper()
	raw, err := svc.symbol(context.Background(), []byte(body))
	if err != nil {
		t.Fatalf("symbol handler returned error: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	return out
}

func TestSymbolHandlerConvertsAndAggregates(t *testing.T) {
	ctx := context.Background()

	t.Run("mixed-currency sources all convert to the requested target", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord(), testUSDRecord())
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"crypto-bitcoin":  {Key: "crypto-bitcoin", Price: 65000, Currency: "USD", UpdatedAt: "2026-08-05 18:00:00"},
			"wallex_btctmn":   {Key: "wallex_btctmn", Price: 12057040133, Currency: "IRT", UpdatedAt: "2026-08-05 19:00:00"},
			"tabdeal_btcirt":  {Key: "tabdeal_btcirt", Price: 12074782086, Currency: "IRT", UpdatedAt: "2026-08-05 19:05:00"},
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT", UpdatedAt: "2026-08-05 18:30:00"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}

		// Default target (CURRENCY_DEFAULT_CURRENCY, IRT) — all three
		// sources should count, the USD one converted via the live
		// price_dollar_rl rate rather than excluded.
		out := symbolResponse(t, svc, `{"symbol":"btc"}`)
		if out["currency"] != "IRT" {
			t.Fatalf("default currency = %v, want IRT", out["currency"])
		}
		if out["sample_size"].(float64) != 3 {
			t.Fatalf("expected all 3 sources to convert and count, got sample_size=%v", out["sample_size"])
		}

		// Explicit target: USD — the wallex/tabdeal Toman sources convert
		// back through the same rate, tgju's own USD source is untouched.
		out = symbolResponse(t, svc, `{"symbol":"btc","currency":"USD"}`)
		if out["currency"] != "USD" {
			t.Fatalf("explicit currency = %v, want USD", out["currency"])
		}
		if out["sample_size"].(float64) != 3 {
			t.Fatalf("expected all 3 sources to convert to USD too, got sample_size=%v", out["sample_size"])
		}
		price := out["price"].(float64)
		// wallex/tabdeal (already Toman-native) convert to USD via the
		// live price_dollar_rl rate (187,995 Toman/USD) and should land
		// close to tgju's own ~65000 USD reading.
		if price < 60000 || price > 70000 {
			t.Fatalf("USD-converted average = %v, want roughly ~65000", price)
		}
	})

	t.Run("unknown target currency yields bad request, not a guess", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord())
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"wallex_btctmn": {Key: "wallex_btctmn", Price: 100, Currency: "IRT"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		_, err = svc.symbol(ctx, []byte(`{"symbol":"btc","currency":"ZZZ"}`))
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("err = %v, want core.ErrBadRequest for an unresolvable currency", err)
		}
	})

	t.Run("country resolves to its currency, same as passing it directly", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord(), testUSDRecord())
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"crypto-bitcoin":  {Key: "crypto-bitcoin", Price: 65000, Currency: "USD", UpdatedAt: "2026-08-05 18:00:00"},
			"wallex_btctmn":   {Key: "wallex_btctmn", Price: 12057040133, Currency: "IRT", UpdatedAt: "2026-08-05 19:00:00"},
			"tabdeal_btcirt":  {Key: "tabdeal_btcirt", Price: 12074782086, Currency: "IRT", UpdatedAt: "2026-08-05 19:05:00"},
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT", UpdatedAt: "2026-08-05 18:30:00"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		byCurrency := symbolResponse(t, svc, `{"symbol":"btc","currency":"USD"}`)
		byCountry := symbolResponse(t, svc, `{"symbol":"btc","country":"US"}`)
		if byCountry["currency"] != "USD" {
			t.Fatalf("country US should resolve to USD, got %v", byCountry["currency"])
		}
		if byCountry["price"] != byCurrency["price"] {
			t.Fatalf("country-resolved price %v should match explicit-currency price %v", byCountry["price"], byCurrency["price"])
		}
	})

	t.Run("unknown country code yields bad request, not a guess", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord())
		_, err := svc.symbol(ctx, []byte(`{"symbol":"btc","country":"ZZ"}`))
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("err = %v, want core.ErrBadRequest for an unresolvable country", err)
		}
	})

	t.Run("unknown symbol", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord())
		_, err := svc.symbol(ctx, []byte(`{"symbol":"nope"}`))
		if !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("expected core.ErrNotFound, got %v", err)
		}
	})

	t.Run("known symbol, no data yet", func(t *testing.T) {
		svc := testServiceWithRecords(t, testBTCRecord())
		_, err := svc.symbol(ctx, []byte(`{"symbol":"btc"}`))
		if !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("expected core.ErrNotFound for a symbol with no data, got %v", err)
		}
	})

	t.Run("aggregate max picks the highest converted value", func(t *testing.T) {
		p := testBTCRecord()
		p.Aggregate = "max"
		svc := testServiceWithRecords(t, p)
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"wallex_btctmn":  {Key: "wallex_btctmn", Price: 100, Currency: "IRT"},
			"tabdeal_btcirt": {Key: "tabdeal_btcirt", Price: 200, Currency: "IRT"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		out := symbolResponse(t, svc, `{"symbol":"btc","currency":"IRT"}`)
		if out["price"].(float64) != 200 {
			t.Fatalf("max aggregate price = %v, want 200", out["price"])
		}
	})

	t.Run("aggregate min picks the lowest converted value", func(t *testing.T) {
		p := testBTCRecord()
		p.Aggregate = "min"
		svc := testServiceWithRecords(t, p)
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"wallex_btctmn":  {Key: "wallex_btctmn", Price: 100, Currency: "IRT"},
			"tabdeal_btcirt": {Key: "tabdeal_btcirt", Price: 200, Currency: "IRT"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		out := symbolResponse(t, svc, `{"symbol":"btc","currency":"IRT"}`)
		if out["price"].(float64) != 100 {
			t.Fatalf("min aggregate price = %v, want 100", out["price"])
		}
	})

	t.Run("symbol default_currency applies when the request omits one", func(t *testing.T) {
		p := testBTCRecord()
		p.DefaultCurrency = "USD"
		svc := testServiceWithRecords(t, p, testUSDRecord())
		_, err := svc.store.UpsertAll(ctx, map[string]Quote{
			"crypto-bitcoin":  {Key: "crypto-bitcoin", Price: 65000, Currency: "USD"},
			"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		out := symbolResponse(t, svc, `{"symbol":"btc"}`)
		if out["currency"] != "USD" {
			t.Fatalf("currency = %v, want the symbol's own default_currency USD", out["currency"])
		}
	})
}

func TestItemHandlerOptionalCurrencyConversion(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithRecords(t, testUSDRecord())
	_, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT", UpdatedAt: "2026-08-05 18:00:00"},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	t.Run("no currency requested converts into CURRENCY_DEFAULT_CURRENCY (IRT)", func(t *testing.T) {
		raw, err := svc.item(ctx, []byte(`{"key":"price_dollar_rl"}`))
		if err != nil {
			t.Fatalf("item: %v", err)
		}
		var q Quote
		json.Unmarshal(raw, &q)
		if q.Currency != "IRT" || q.Price != 187995 {
			t.Fatalf("q = %+v, want IRT 187995 (default, same as /symbol)", q)
		}
	})

	t.Run("currency requested converts the price", func(t *testing.T) {
		raw, err := svc.item(ctx, []byte(`{"key":"price_dollar_rl","currency":"IRT"}`))
		if err != nil {
			t.Fatalf("item: %v", err)
		}
		var q Quote
		json.Unmarshal(raw, &q)
		if q.Currency != "IRT" {
			t.Fatalf("q.Currency = %q, want IRT", q.Currency)
		}
		if q.Price != 187995 {
			t.Fatalf("q.Price = %v, want 187995 (already Toman-native)", q.Price)
		}
	})

	t.Run("unresolvable currency is a bad request", func(t *testing.T) {
		_, err := svc.item(ctx, []byte(`{"key":"price_dollar_rl","currency":"ZZZ"}`))
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("err = %v, want core.ErrBadRequest", err)
		}
	})

	t.Run("country resolves to a currency when currency is omitted", func(t *testing.T) {
		raw, err := svc.item(ctx, []byte(`{"key":"price_dollar_rl","country":"IR"}`))
		if err != nil {
			t.Fatalf("item: %v", err)
		}
		var q Quote
		json.Unmarshal(raw, &q)
		if q.Currency != "IRR" || q.Price != 1879950 {
			t.Fatalf("q = %+v, want IRR 1879950 (IR resolves to IRR)", q)
		}
	})

	t.Run("unknown country code is a bad request", func(t *testing.T) {
		_, err := svc.item(ctx, []byte(`{"key":"price_dollar_rl","country":"ZZ"}`))
		if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("err = %v, want core.ErrBadRequest", err)
		}
	})
}

func TestLatestHandlerCountryResolution(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithRecords(t, testUSDRecord())
	_, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT", UpdatedAt: "2026-08-05 18:00:00"},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	raw, err := svc.latest(ctx, []byte(`{"items":["price_dollar_rl"],"country":"IR"}`))
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	var out struct {
		Quotes map[string]Quote `json:"quotes"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	q, ok := out.Quotes["price_dollar_rl"]
	if !ok {
		t.Fatal("expected price_dollar_rl in the response")
	}
	if q.Currency != "IRR" || q.Price != 1879950 {
		t.Fatalf("q = %+v, want IRR 1879950 (IR resolves to IRR)", q)
	}

	if _, err := svc.latest(ctx, []byte(`{"items":["price_dollar_rl"],"country":"ZZ"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest for an unknown country", err)
	}
}

func TestHistoryHandlerValidation(t *testing.T) {
	svc := testServiceWithRecords(t, SymbolRecord{
		Symbol:  "bitcoin",
		Sources: []SymbolSource{{Source: "tgju", Key: "crypto-bitcoin"}},
	})
	ctx := context.Background()

	if _, err := svc.history(ctx, []byte(`{"days":7}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("missing symbol error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"bitcoin","days":"nope"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid days error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"bitcoin","candles":-1}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("negative candles error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"bitcoin","days":9000}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("over-long window error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"bitcoin","candles":9000}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("too-many-candles error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"no-such-symbol"}`)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("unknown symbol error = %v, want core.ErrNotFound", err)
	}
	if _, err := svc.history(ctx, []byte(`{"symbol":"bitcoin","days":7}`)); !errors.Is(err, errHistoryUnavailable) {
		t.Fatalf("disabled history error = %v, want errHistoryUnavailable", err)
	}
}

func TestHistoryRawHandlerValidation(t *testing.T) {
	svc := testServiceWithRecords(t)
	ctx := context.Background()

	if _, err := svc.historyRaw(ctx, []byte(`{"limit":"10"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("missing key error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.historyRaw(ctx, []byte(`{"key":"btc","limit":"nope"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid limit error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.historyRaw(ctx, []byte(`{"key":"btc","limit":-1}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("negative limit error = %v, want core.ErrBadRequest", err)
	}
	if _, err := svc.historyRaw(ctx, []byte(`{"key":"btc","limit":"10"}`)); !errors.Is(err, errHistoryUnavailable) {
		t.Fatalf("disabled history error = %v, want errHistoryUnavailable", err)
	}
}
