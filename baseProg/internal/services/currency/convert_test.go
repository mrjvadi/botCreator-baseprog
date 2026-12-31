package currency

import (
	"context"
	"errors"
	"testing"
	"time"

	"baseprog/internal/core"
)

func testConverter(t *testing.T, records ...SymbolRecord) *converter {
	t.Helper()
	return &converter{store: newTestStore(t), symbols: newSymbolIndex(records)}
}

func TestRateToIRTBaseCases(t *testing.T) {
	c := testConverter(t)
	ctx := context.Background()

	if _, err := c.rateToIRT(ctx, ""); err == nil {
		t.Fatal("rateToIRT(\"\") must error: unknown unit is never rate 1 (B2-P1-02)")
	}
	if r, err := c.rateToIRT(ctx, "IRT"); err != nil || r != 1 {
		t.Fatalf("rateToIRT(IRT) = %v, %v; want 1, nil", r, err)
	}
	if r, err := c.rateToIRT(ctx, "IRR"); err != nil || r != 0.1 {
		t.Fatalf("rateToIRT(IRR) = %v, %v; want 0.1, nil (Rial = Toman ÷ 10)", r, err)
	}
	// Case-insensitive.
	if r, err := c.rateToIRT(ctx, "irr"); err != nil || r != 0.1 {
		t.Fatalf("rateToIRT(\"irr\") = %v, %v; want 0.1, nil", r, err)
	}
}

func TestRateToIRTFromCatalogedWorldCurrency(t *testing.T) {
	c := testConverter(t, testUSDRecord())
	ctx := context.Background()
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 187995, Currency: "IRT"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	r, err := c.rateToIRT(ctx, "USD")
	if err != nil {
		t.Fatalf("rateToIRT(USD): %v", err)
	}
	if r != 187995 {
		t.Fatalf("rateToIRT(USD) = %v, want 187995 (price_dollar_rl's own price)", r)
	}
}

func TestRateToIRTUnknownCurrencyIsBadRequest(t *testing.T) {
	c := testConverter(t)
	_, err := c.rateToIRT(context.Background(), "ZZZ")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func TestRateToIRTCatalogedButNoDataYetIsNotFound(t *testing.T) {
	c := testConverter(t, testUSDRecord()) // catalogued, but never upserted
	_, err := c.rateToIRT(context.Background(), "USD")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestRateToIRTOnlyUsesTomanNativeSources(t *testing.T) {
	// A currency symbol with a non-Toman source (misconfigured, or just a
	// symbol that happens to share a code) must not be used as a rate —
	// only genuinely Toman-denominated sources count.
	c := testConverter(t, SymbolRecord{
		Symbol:  "xyz",
		Sources: []SymbolSource{{Source: "tgju", Key: "xyz_key", Currency: "USD"}},
	})
	if _, err := c.store.UpsertAll(context.Background(), map[string]Quote{
		"xyz_key": {Key: "xyz_key", Price: 100, Currency: "USD"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	_, err := c.rateToIRT(context.Background(), "XYZ")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound (no Toman-native source to derive a rate from)", err)
	}
}

func TestConvertIdentityAndNoOp(t *testing.T) {
	c := testConverter(t)
	ctx := context.Background()

	if v, err := c.convert(ctx, 100, "USD", "USD"); err != nil || v != 100 {
		t.Fatalf("convert(100, USD, USD) = %v, %v; want 100, nil", v, err)
	}
	// Empty "from" means "already in the target unit" — never guessed,
	// just treated as already-correct.
	if v, err := c.convert(ctx, 100, "", "USD"); err != nil || v != 100 {
		t.Fatalf("convert(100, \"\", USD) = %v, %v; want 100, nil", v, err)
	}
}

func TestConvertIRRToIRT(t *testing.T) {
	c := testConverter(t)
	v, err := c.convert(context.Background(), 1879950, "IRR", "IRT")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if v != 187995 {
		t.Fatalf("convert(1879950, IRR, IRT) = %v, want 187995", v)
	}
}

func TestConvertThroughLiveWorldCurrencyRate(t *testing.T) {
	c := testConverter(t, testUSDRecord())
	ctx := context.Background()
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 100000, Currency: "IRT"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	// 1 USD == 100,000 IRT here; converting 2 USD should give 200,000 IRT.
	v, err := c.convert(ctx, 2, "USD", "IRT")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if v != 200000 {
		t.Fatalf("convert(2, USD, IRT) = %v, want 200000", v)
	}
	// And the reverse: 50,000 IRT should be 0.5 USD.
	v, err = c.convert(ctx, 50000, "IRT", "USD")
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if v != 0.5 {
		t.Fatalf("convert(50000, IRT, USD) = %v, want 0.5", v)
	}
}

func TestConvertUnknownTargetIsBadRequest(t *testing.T) {
	c := testConverter(t)
	_, err := c.convert(context.Background(), 100, "IRR", "ZZZ")
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func threeSourceSymbol() SymbolRecord {
	return SymbolRecord{
		Symbol: "xyz",
		Sources: []SymbolSource{
			{Source: "tgju", Key: "k1", Currency: "IRR"},
			{Source: "wallex", Key: "k2", Currency: "IRR"},
			{Source: "tabdeal", Key: "k3", Currency: "IRR"},
		},
	}
}

func TestAggregateSourceWithEmptyTimestampDoesNotBlankOutTheRest(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR", UpdatedAt: "2026-09-01 10:00:00"},
		"k2": {Key: "k2", Price: 200, Currency: "IRR", UpdatedAt: ""}, // e.g. Bitpin before its own timestamp bug was fixed
		"k3": {Key: "k3", Price: 300, Currency: "IRR", UpdatedAt: "2026-09-02 10:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.UpdatedAt != "2026-09-01 10:00:00" {
		t.Fatalf("UpdatedAt = %q, want the oldest REAL timestamp (2026-09-01 10:00:00), not blanked out by k2's empty one", res.UpdatedAt)
	}
}

func TestAggregateComputesMinMaxMedianStdDev(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR"},
		"k2": {Key: "k2", Price: 200, Currency: "IRR"},
		"k3": {Key: "k3", Price: 300, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Min != 100 {
		t.Errorf("Min = %v, want 100", res.Min)
	}
	if res.Max != 300 {
		t.Errorf("Max = %v, want 300", res.Max)
	}
	if res.Median != 200 {
		t.Errorf("Median = %v, want 200", res.Median)
	}
	// Population stddev of [100,200,300]: mean 200, sumSq 20000, /3, sqrt
	// ≈ 81.65 — rounded, since IRR/IRT are always whole numbers (see
	// isWholeNumberCurrency).
	if res.StdDev != 82 {
		t.Errorf("StdDev = %v, want 82 (rounded)", res.StdDev)
	}
}

func TestAggregateMinMaxMedianWithASingleSourceAllEqualPriceAndZeroStdDev(t *testing.T) {
	ctx := context.Background()
	sym := testUSDRecord() // single source
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 1879950, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Min != 1879950 || res.Max != 1879950 || res.Median != 1879950 {
		t.Errorf("Min/Max/Median = %v/%v/%v, want all 1879950", res.Min, res.Max, res.Median)
	}
	if res.StdDev != 0 {
		t.Errorf("StdDev = %v, want 0 for a single source", res.StdDev)
	}
}

func testPriorityProviders() providerIndex {
	return newProviderIndex([]Provider{
		{ID: "tgju", Kind: "poll", Enabled: true, PollInterval: time.Minute},
		{ID: "wallex", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
		{ID: "tabdeal", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
	})
}

func TestAggregatePriorityPicksFirstHealthySourceInListOrder(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	sym.Aggregate = "priority"
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR"},
		"k2": {Key: "k2", Price: 200, Currency: "IRR"},
		"k3": {Key: "k3", Price: 300, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	c.providers = testPriorityProviders()
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	// Only wallex ("k2") is recorded healthy; tgju ("k1", first in list
	// order) and tabdeal never had activity recorded, so they're offline.
	c.health.record(ctx, "wallex", true, 0, "")

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 200 {
		t.Fatalf("priority price = %v, want 200 (wallex — the first healthy source, even though tgju is first in list order)", res.Price)
	}
}

// Regression test: SymbolSource.Source spelled with different casing
// than the health tracker's normalized (always-lowercase) provider ids
// must still resolve to the right health record — pickPriority used to
// look up health.Snapshot with the raw, un-normalized source string.
func TestAggregatePriorityNormalizesSourceCasingForHealthLookup(t *testing.T) {
	ctx := context.Background()
	sym := SymbolRecord{
		Symbol:    "xyz",
		Aggregate: "priority",
		Sources: []SymbolSource{
			{Source: "Wallex", Key: "k2", Currency: "IRR"}, // mixed case, unlike the agent's always-lowercase "wallex"
		},
	}
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k2": {Key: "k2", Price: 200, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	c.providers = testPriorityProviders()
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	c.health.record(ctx, "wallex", true, 0, "") // always-lowercase, as every real agent writes it

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 200 {
		t.Fatalf("priority price = %v, want 200 (a case-insensitive health lookup should still find \"wallex\"'s healthy record)", res.Price)
	}
}

func TestAggregatePriorityFallsBackToFirstAvailableWhenNoneHealthy(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	sym.Aggregate = "priority"
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR"},
		"k2": {Key: "k2", Price: 200, Currency: "IRR"},
		"k3": {Key: "k3", Price: 300, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	c.providers = testPriorityProviders()
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	// No provider ever recorded — everything's offline.

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 100 {
		t.Fatalf("priority price = %v, want 100 (fallback to the first available value at all, like every other mode)", res.Price)
	}
}

func TestAggregatePrioritySkipsDisabledProviderEvenIfHealthy(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	sym.Aggregate = "priority"
	c := testConverter(t, sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR"},
		"k2": {Key: "k2", Price: 200, Currency: "IRR"},
		"k3": {Key: "k3", Price: 300, Currency: "IRR"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	c.providers = newProviderIndex([]Provider{
		{ID: "tgju", Kind: "poll", Enabled: false, PollInterval: time.Minute}, // disabled despite being healthy
		{ID: "wallex", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
		{ID: "tabdeal", Kind: "websocket", Enabled: true, ReconnectDelay: time.Minute},
	})
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	c.health.record(ctx, "tgju", true, 0, "")
	c.health.record(ctx, "wallex", true, 0, "")

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 200 {
		t.Fatalf("priority price = %v, want 200 (tgju is healthy but disabled, so wallex should win)", res.Price)
	}
}

// A registry-tracked provider whose price simply has not moved must NOT
// be treated as stale. This is the regression test for a real bug: the
// dollar failed over to its tether-derived fallbacks whenever tgju's
// price sat still, because tgju's timestamp records when the price last
// *changed*, not whether the feed is alive — and in a quiet market it
// stops advancing while tgju keeps returning all 963 quotes every 60s.
func TestAggregatePriorityKeepsAHealthySourceWithAnUnchangedPrice(t *testing.T) {
	ctx := context.Background()
	sym := threeSourceSymbol()
	sym.Aggregate = "priority"
	c := testConverter(t, sym)
	c.providers = testPriorityProviders()
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	for _, id := range []string{"tgju", "wallex", "tabdeal"} {
		c.health.record(ctx, id, true, 0, "")
	}

	// tgju is delivering fine, but its price last changed 40 minutes ago.
	stale := time.Now().In(tehranLocation).Add(-40 * time.Minute).Format("2006-01-02 15:04:05")
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR", UpdatedAt: stale},
		"k2": {Key: "k2", Price: 200, Currency: "IRR", UpdatedAt: time.Now().Format("2006-01-02 15:04:05")},
		"k3": {Key: "k3", Price: 300, Currency: "IRR", UpdatedAt: time.Now().Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 100 {
		t.Fatalf("priority price = %v, want 100 (an unchanged price is not a dead feed)", res.Price)
	}
}

// A derived source (usdt_peg_agent's *-usdt-adjust keys) has no registry
// entry and records no health, so health cannot judge it. It must still
// be usable as a fallback — otherwise every alternative gets discarded
// and the failed first source wins anyway, defeating the whole mode.
func TestAggregatePriorityFallsBackToAnUntrackedDerivedSource(t *testing.T) {
	ctx := context.Background()
	sym := SymbolRecord{
		Symbol:    "usd",
		Aggregate: "priority",
		Sources: []SymbolSource{
			{Source: "tgju", Key: "k1", Currency: "IRR"},
			{Source: "tabdeal-usdt-adjust", Key: "k2", Currency: "IRR"},
		},
	}
	c := testConverter(t, sym)
	c.providers = testPriorityProviders() // deliberately has no "tabdeal-usdt-adjust" entry
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)
	// tgju records no activity at all, so health reports it offline.

	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR", UpdatedAt: time.Now().In(tehranLocation).Format("2006-01-02 15:04:05")},
		"k2": {Key: "k2", Price: 200, Currency: "IRR", UpdatedAt: time.Now().Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 200 {
		t.Fatalf("priority price = %v, want 200 (the untracked derived source must be usable as a fallback)", res.Price)
	}
}

// The freshness rule that does apply to untracked derived sources: their
// own timestamp really is "when we computed this", restamped every tick,
// so an old one means the derivation stopped.
func TestAggregatePrioritySkipsAnUntrackedSourceThatStoppedUpdating(t *testing.T) {
	ctx := context.Background()
	sym := SymbolRecord{
		Symbol:    "usd",
		Aggregate: "priority",
		Sources: []SymbolSource{
			{Source: "tabdeal-usdt-adjust", Key: "k1", Currency: "IRR"},
			{Source: "nobitex-usdt-adjust", Key: "k2", Currency: "IRR"},
		},
	}
	c := testConverter(t, sym)
	c.providers = testPriorityProviders()
	c.health = newHealthTracker(newTestRedis(t), c.providers, nil)

	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"k1": {Key: "k1", Price: 100, Currency: "IRR", UpdatedAt: time.Now().Add(-30 * time.Minute).Format("2006-01-02 15:04:05")},
		"k2": {Key: "k2", Price: 200, Currency: "IRR", UpdatedAt: time.Now().Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	res, err := c.aggregate(ctx, sym, "IRR")
	if err != nil {
		t.Fatalf("aggregate: %v", err)
	}
	if res.Price != 200 {
		t.Fatalf("priority price = %v, want 200 (the first derived source stopped being recomputed)", res.Price)
	}
}

func TestQuoteAge(t *testing.T) {
	now := time.Date(2026, 9, 15, 7, 52, 0, 0, time.UTC)

	// tgju's Tehran wall clock is UTC+3:30, so 11:22 Tehran IS "now".
	if age, ok := quoteAge("tgju", "2026-09-15 11:22:00", now); !ok || age != 0 {
		t.Errorf("tgju age = %v (ok=%v), want 0 — a Tehran timestamp must be read in Tehran's zone", age, ok)
	}
	if age, ok := quoteAge("tabdeal", "2026-09-15 07:47:00", now); !ok || age != 5*time.Minute {
		t.Errorf("tabdeal age = %v (ok=%v), want 5m", age, ok)
	}
	if _, ok := quoteAge("tgju", "", now); ok {
		t.Error("a missing timestamp must report unknown, not a zero age")
	}
	if _, ok := quoteAge("tgju", "not a timestamp", now); ok {
		t.Error("an unparseable timestamp must report unknown, not a zero age")
	}
}
