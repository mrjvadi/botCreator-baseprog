package currency

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Which upstream a price came from is this platform's own business and
// must never reach a consumer — a standing product rule, not a
// preference. These tests pin that rule to the wire format itself so a
// future field addition can't quietly re-open the leak: source identity
// belongs only in the admin-facing /providers and /quality endpoints and
// in the catalog, never on a quote or a consumer event.

func TestQuoteJSONNeverCarriesSource(t *testing.T) {
	q := Quote{
		Key:      "btc",
		Price:    100,
		Currency: "IRT",
		Source:   "wallex", // stamped internally by applyQuality
	}
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(data), "wallex") {
		t.Fatalf("Quote JSON leaks its source: %s", data)
	}
	if strings.Contains(string(data), `"source"`) {
		t.Fatalf("Quote JSON still has a source field: %s", data)
	}
}

func TestQuoteUpdatedV1NeverCarriesSource(t *testing.T) {
	var published [][]byte
	publish := func(subject string, data []byte) error { published = append(published, data); return nil }

	publishQuoteUpdatedV1(publish, map[string]Quote{
		"tabdeal_btcirt": {Key: "tabdeal_btcirt", Price: 100, Source: "tabdeal"},
	})
	if len(published) != 1 {
		t.Fatalf("expected one publish, got %d", len(published))
	}
	if strings.Contains(string(published[0]), `"source"`) {
		t.Fatalf("currency.quote.updated.v1 still carries a source field: %s", published[0])
	}
	if strings.Contains(string(published[0]), `"tabdeal"`) {
		t.Fatalf("currency.quote.updated.v1 leaks a provider name: %s", published[0])
	}
}

func TestSymbolPriceChangedV1NeverCarriesSource(t *testing.T) {
	var published [][]byte
	publish := func(subject string, data []byte) error { published = append(published, data); return nil }

	sym := SymbolRecord{
		Symbol:  "usd",
		Aliases: []SymbolAlias{{Language: "fa", Labels: []string{"دلار آمریکا"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}},
	}
	res := aggregateResult{Price: 101000, Currency: "IRT", SampleSize: 1, UpdatedAt: "2026-09-12 10:05:00"}
	publishSymbolPriceChangedV1(publish, sym, res, 100000, "up", 99500, 101200, true,
		[]Candle{{Time: time.Now().UTC(), Open: 100000, High: 101000, Low: 100000, Close: 101000}})

	if len(published) != 1 {
		t.Fatalf("expected one publish, got %d", len(published))
	}
	payload := string(published[0])
	for _, forbidden := range []string{`"source"`, "tgju", "price_dollar_rl"} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("currency.symbol.price_changed.v1 leaks %q: %s", forbidden, payload)
		}
	}
}
