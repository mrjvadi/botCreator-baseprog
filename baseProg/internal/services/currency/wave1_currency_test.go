package currency

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// B2-P1-01: invalid never contributes; warning is labeled on public
// and fail-closed on money.
func TestWave1InvalidExcludedWarningLabeled(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	now := time.Now()
	ts := now.Format("2006-01-02 15:04:05")
	_, err := store.UpsertAll(ctx, map[string]Quote{
		"bad_key":  {Key: "bad_key", Price: 999999, Currency: "IRT", UpdatedAt: ts, Quality: "invalid"},
		"warn_key": {Key: "warn_key", Price: 100, Currency: "IRT", UpdatedAt: ts, Quality: "warning"},
	})
	if err != nil {
		t.Fatal(err)
	}
	sym := SymbolRecord{Symbol: "x", Aggregate: "average", Sources: []SymbolSource{
		{Source: "a", Key: "bad_key", Currency: "IRT"},
		{Source: "b", Key: "warn_key", Currency: "IRT"},
	}}
	c := &converter{store: store, symbols: newSymbolIndex(nil)}
	res, err := c.aggregate(ctx, sym, "IRT")
	if err != nil {
		t.Fatal(err)
	}
	if res.Price != 100 || res.Quality != "warning" || !res.Degraded {
		t.Fatalf("public aggregate = %+v, want price 100 labeled warning/degraded, invalid excluded", res)
	}
	if _, err := c.aggregateAt(ctx, sym, "IRT", 300*time.Second, now); err == nil {
		t.Fatal("money aggregate with only warning/invalid sources must fail closed")
	}
	// Invalid-only conversion rate never prices.
	usd := SymbolRecord{Symbol: "usd", Sources: []SymbolSource{{Source: "a", Key: "bad_key", Currency: "IRT"}}}
	c2 := &converter{store: store, symbols: newSymbolIndex([]SymbolRecord{usd})}
	if _, err := c2.rateToIRT(ctx, "USD"); err == nil {
		t.Fatal("invalid-only rate must not price")
	}
}

// B2-P1-02: unit allowlists and empty-unit refusal.
func TestWave1UnitAllowlists(t *testing.T) {
	cases := []struct{ got, want string }{
		{iranianPairCurrency("BTCIRT"), "IRT"},
		{iranianPairCurrency("BTCTMN"), "IRT"},
		{iranianPairCurrency("BTCUSDT"), "USD"},
		{iranianPairCurrency("BTCETH"), ""},
		{binanceCurrencyForSymbol("BTCUSDT"), "USD"},
		{binanceCurrencyForSymbol("BTCETH"), ""},
		{binanceCurrencyForSymbol("USDTTRY"), "TRY"},
		{krakenCurrencyForSymbol("BTC/USD"), "USD"},
		{krakenCurrencyForSymbol("BTC/EUR"), "EUR"},
		{krakenCurrencyForSymbol("BTCUSDT"), ""},
		{biquoteCurrencyForSymbol("XAUUSD"), "USD"},
		{biquoteCurrencyForSymbol("EURJPY"), "JPY"},
		{biquoteCurrencyForSymbol("FOOBAR"), ""},
		{biquoteCurrencyForSymbol("UKOIL"), "USD"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("unit = %q, want %q", tc.got, tc.want)
		}
	}
	c := &converter{store: newTestStore(t), symbols: newSymbolIndex(nil)}
	if _, err := c.rateToIRT(context.Background(), ""); err == nil {
		t.Fatal("empty unit must never be rate 1")
	}
}

// B2-P1-02: converting a quote converts every monetary field.
func TestWave1ConvertQuoteAllFields(t *testing.T) {
	ctx := context.Background()
	usd := SymbolRecord{Symbol: "usd", Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}}}
	svc, _ := newTestServiceWithRedis(t, usd)
	ts := time.Now().Format("2006-01-02 15:04:05")
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 50000, Currency: "IRT", UpdatedAt: ts},
	}); err != nil {
		t.Fatal(err)
	}
	q := Quote{Key: "k", Price: 100, High: 110, Low: 90, Change: 5, ChangePct: 5, Currency: "USD"}
	out, err := svc.convertQuote(ctx, q, "IRT", true)
	if err != nil {
		t.Fatal(err)
	}
	if out.Price != 5000000 || out.High != 5500000 || out.Low != 4500000 || out.Change != 250000 || out.ChangePct != 5 || out.Currency != "IRT" {
		t.Fatalf("converted = %+v, want all monetary fields x50000, pct unchanged", out)
	}
}

// B2-P1-04: oversized HTTP body, unsubscribed symbols, malformed keys.
func TestWave1ExternalCaps(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(strings.Repeat("x", maxHTTPBodyBytes+1)))
	}))
	defer big.Close()
	tgju := &tgjuClient{url: big.URL, http: big.Client()}
	if _, err := tgju.fetchAll(context.Background()); err == nil {
		t.Fatal("oversized tgju body must be an explicit error")
	}
	// Unsubscribed tabdeal symbol is dropped.
	store := newTestStore(t)
	a := &tabdealWSAgent{store: store, symbols: []string{"BTCIRT"}}
	a.handleMessage(context.Background(), []byte(`{"stream":"x","data":{"s":"ETHUSDT","b":[["100","1"]],"a":[["101","1"]]}}`))
	if _, ok, _ := store.Get(context.Background(), "tabdeal_ethusdt"); ok {
		t.Fatal("unsubscribed symbol was stored")
	}
	a.handleMessage(context.Background(), []byte(`{"stream":"x","data":{"s":"BTCIRT","b":[["100","1"]],"a":[["101","1"]]}}`))
	q, ok, _ := store.Get(context.Background(), "tabdeal_btcirt")
	if !ok || q.Currency != "IRT" {
		t.Fatalf("subscribed symbol = %+v ok=%v", q, ok)
	}
	if validUpstreamKey("../evil") || validUpstreamKey("a b") || !validUpstreamKey("price_dollar_rl") {
		t.Fatal("upstream key shape validation wrong")
	}
}

// B2-P1-05: atomic create, version CAS, corrupt record counted,
// key conflict, owner stamping.
func TestWave1CatalogAtomicCAS(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	catalog := NewSymbolStore(rdb)
	rec := SymbolRecord{Symbol: "x", Owner: "crypto-sync",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"X"}}},
		Sources: []SymbolSource{{Source: "coinmarketcap", Key: "coinmarketcap_x", Currency: "USD"}}}
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs[i] = catalog.Create(ctx, rec) }(i)
	}
	wg.Wait()
	wins := 0
	for _, err := range errs {
		if err == nil {
			wins++
		}
	}
	if wins != 1 {
		t.Fatalf("concurrent create wins = %d, want exactly 1", wins)
	}
	stored, ok, err := catalog.Get(ctx, "x")
	if err != nil || !ok || stored.Version != 1 {
		t.Fatalf("stored = %+v ok=%v err=%v", stored, ok, err)
	}
	// Admin edit based on version 1 wins; sync edit based on stale
	// version 1 then conflicts and does not overwrite.
	admin := stored
	admin.Owner = "admin"
	admin.Aliases = []SymbolAlias{{Language: "fa", Labels: []string{"ادمین"}}}
	if err := catalog.Update(ctx, admin); err != nil {
		t.Fatal(err)
	}
	stale := stored
	stale.Aliases = []SymbolAlias{{Language: "en", Labels: []string{"stale"}}}
	if err := catalog.Update(ctx, stale); err != ErrSymbolConflict {
		t.Fatalf("stale update err = %v, want conflict", err)
	}
	after, _, _ := catalog.Get(ctx, "x")
	if after.Owner != "admin" || after.Version != 2 {
		t.Fatalf("after = %+v, want admin owner version 2", after)
	}
	if ownedByCryptoSync(after) {
		t.Fatal("admin-owned record must not be crypto-sync owned")
	}
	// Corrupt record: skipped but load still returns the healthy ones.
	rdb.Set(ctx, catalogKey("broken"), "{not json", 0)
	rdb.SAdd(ctx, catalogIndexKey, "broken")
	records, err := catalog.LoadAll(ctx)
	if err != nil || len(records) != 1 {
		t.Fatalf("LoadAll = %d records err=%v, want 1 healthy", len(records), err)
	}
	// Key conflict through the admin write path.
	svc, _ := newTestServiceWithRedis(t, after)
	svc.catalog = catalog
	conflict := SymbolRecord{Symbol: "y", Sources: []SymbolSource{{Source: "coinmarketcap", Key: "coinmarketcap_x", Currency: "USD"}}}
	if err := svc.checkKeyConflict(conflict); err == nil {
		t.Fatal("raw key claimed by another symbol must conflict")
	}
}

// B2-P1-07/08/09 regression: NaN batch isolation, non-contributing
// age, token masking stay closed.
func TestWave1NaNBatchAndMasking(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	ts := time.Now().Format("2006-01-02 15:04:05")
	changed, err := store.UpsertAll(ctx, map[string]Quote{
		"good": {Key: "good", Price: 10, Currency: "IRT", UpdatedAt: ts},
		"nan":  {Key: "nan", Price: math.NaN(), Currency: "IRT", UpdatedAt: ts},
		"inf":  {Key: "inf", Price: math.Inf(1), Currency: "IRT", UpdatedAt: ts},
	})
	if err != nil || len(changed) != 1 {
		t.Fatalf("changed=%v err=%v, want only the healthy quote", changed, err)
	}
	masked := sanitizeErrorText("dial wss://x/?id=SECRETTOKEN123 failed")
	if strings.Contains(masked, "SECRETTOKEN123") {
		t.Fatalf("token leaked in masked error: %q", masked)
	}
}

// B2-P1-14: seed-on-empty (including gram and usd), non-empty untouched.
func TestWave1SeedOnEmpty(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "symbols.yaml")
	seed := "symbols:\n  - symbol: USD\n    label: دلار\n    sources:\n      - source: tgju\n        key: price_dollar_rl\n        currency: IRR\n  - symbol: gram\n    label: گرم\n    aggregate: priority\n    sources:\n      - source: binance\n        key: binance_gramusdt\n        currency: USD\n"
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	catalog := NewSymbolStore(newTestRedis(t))
	records := seedCatalogIfEmpty(ctx, catalog, path, nil)
	if len(records) != 2 {
		t.Fatalf("seeded %d records, want 2", len(records))
	}
	byID := map[string]SymbolRecord{}
	for _, r := range records {
		byID[r.Symbol] = r
	}
	if _, ok := byID["usd"]; !ok {
		t.Fatal("usd not seeded")
	}
	if g, ok := byID["gram"]; !ok || g.Owner != "seed" {
		t.Fatalf("gram = %+v ok=%v", g, ok)
	}
	again := seedCatalogIfEmpty(ctx, catalog, path, records)
	if len(again) != 2 {
		t.Fatalf("non-empty catalog reseeded: %d", len(again))
	}
}

// Event carries age/quality (B2-P1-03 cheap part).
func TestWave1EventCarriesAgeQuality(t *testing.T) {
	age := int64(42)
	var payload []byte
	publish := func(subject string, data []byte) error { payload = data; return nil }
	res := aggregateResult{Price: 10, Currency: "IRT", AgeSeconds: &age, Stale: true, Quality: "warning", Degraded: true}
	publishSymbolPriceChangedV1(publish, SymbolRecord{Symbol: "x"}, res, 9, "up", 0, 0, false, nil)
	var evt map[string]any
	if err := json.Unmarshal(payload, &evt); err != nil {
		t.Fatal(err)
	}
	if evt["age_seconds"] != float64(42) || evt["stale"] != true || evt["quality"] != "warning" || evt["degraded"] != true {
		t.Fatalf("event = %v", evt)
	}
}
