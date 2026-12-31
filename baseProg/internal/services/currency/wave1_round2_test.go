package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// B2-P1-05 round 2: two concurrent creates with different symbols
// sharing one raw key yield exactly one winner; the loser gets an
// explicit raw-key conflict and writes/claims nothing. Real
// goroutine concurrency against miniredis Lua.
func TestRound2ConcurrentCreateSameRawKeyOneWinner(t *testing.T) {
	ctx := context.Background()
	catalog := NewSymbolStore(newTestRedis(t))
	const n = 16
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			rec := SymbolRecord{
				Symbol:  fmt.Sprintf("sym%d", i),
				Owner:   "admin",
				Aliases: []SymbolAlias{{Language: "en", Labels: []string{"S"}}},
				Sources: []SymbolSource{{Source: "tgju", Key: "shared_raw_key", Currency: "IRT"}},
			}
			errs[i] = catalog.Create(ctx, rec)
		}(i)
	}
	close(start)
	wg.Wait()
	wins, conflicts := 0, 0
	winner := ""
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
			winner = fmt.Sprintf("sym%d", i)
		case errors.Is(err, ErrRawKeyConflict):
			conflicts++
		default:
			t.Fatalf("create %d err = %v, want nil or raw-key conflict", i, err)
		}
	}
	if wins != 1 || conflicts != n-1 {
		t.Fatalf("wins=%d conflicts=%d, want exactly 1 winner and %d conflicts", wins, conflicts, n-1)
	}
	records, err := catalog.LoadAll(ctx)
	if err != nil || len(records) != 1 || records[0].Symbol != winner {
		t.Fatalf("catalog = %+v err=%v, want only winner %q", records, err, winner)
	}
	owner, err := catalog.rdb.Get(ctx, rawKeyClaimKey("shared_raw_key")).Result()
	if err != nil || owner != winner {
		t.Fatalf("claim owner = %q err=%v, want winner %q", owner, err, winner)
	}
	// Admin handler surface: a second symbol claiming the same raw
	// key through symbol-create is an explicit bad request.
	svc := testServiceWithCatalog(t)
	svc.catalog = catalog
	if err := svc.refreshCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	body := catalogWriteJSON(t, SymbolRecord{
		Symbol:  "latecomer",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"L"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "shared_raw_key", Currency: "IRT"}},
	})
	if _, err := svc.symbolCreate(ctx, body); err == nil {
		t.Fatal("admin create claiming another symbol's raw key must fail")
	}
}

// B2-P1-05 round 2: claim release on delete and on key change, and
// no claim left behind by a failed create/update.
func TestRound2RawKeyClaimRelease(t *testing.T) {
	ctx := context.Background()
	catalog := NewSymbolStore(newTestRedis(t))
	mk := func(symbol, key string) SymbolRecord {
		return SymbolRecord{Symbol: symbol, Owner: "admin",
			Aliases: []SymbolAlias{{Language: "en", Labels: []string{"S"}}},
			Sources: []SymbolSource{{Source: "tgju", Key: key, Currency: "IRT"}}}
	}
	if err := catalog.Create(ctx, mk("a", "key_a")); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(ctx, mk("b", "key_b")); err != nil {
		t.Fatal(err)
	}
	// Failed update: b tries to steal key_a; record and claims intact.
	b, _, _ := catalog.Get(ctx, "b")
	steal := mk("b", "key_a")
	steal.Version = b.Version
	if err := catalog.Update(ctx, steal); !errors.Is(err, ErrRawKeyConflict) {
		t.Fatalf("steal update err = %v, want raw-key conflict", err)
	}
	after, _, _ := catalog.Get(ctx, "b")
	if after.Sources[0].Key != "key_b" || after.Version != b.Version {
		t.Fatalf("b after failed update = %+v, want untouched", after)
	}
	// Key change releases the old claim: b moves key_b -> key_c, then
	// a new symbol may claim key_b.
	move := mk("b", "key_c")
	move.Version = b.Version
	if err := catalog.Update(ctx, move); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(ctx, mk("c", "key_b")); err != nil {
		t.Fatalf("create with released key_b: %v", err)
	}
	// Delete releases: deleting a frees key_a for a new symbol.
	if err := catalog.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(ctx, mk("d", "key_a")); err != nil {
		t.Fatalf("create with deleted symbol's key_a: %v", err)
	}
	// Failed create claims nothing: e fails on key_a (owned by d),
	// its other key key_e must stay unclaimed.
	e := mk("e", "key_e")
	e.Sources = append(e.Sources, SymbolSource{Source: "tgju", Key: "key_a", Currency: "IRT"})
	if err := catalog.Create(ctx, e); !errors.Is(err, ErrRawKeyConflict) {
		t.Fatalf("create e err = %v, want raw-key conflict", err)
	}
	if err := catalog.Create(ctx, mk("f", "key_e")); err != nil {
		t.Fatalf("key_e was claimed by failed create: %v", err)
	}
}

// B2-P1-05 round 2: carry-over records written before the claim
// index existed are backfilled without stealing, and a legacy sharer
// keeps its key on update but cannot newly claim another's.
func TestRound2RawKeyClaimCarryOver(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	catalog := NewSymbolStore(rdb)
	// Pre-index records written directly, sharing one raw key.
	for _, symbol := range []string{"legacy1", "legacy2"} {
		rec := SymbolRecord{Symbol: symbol, Version: 3,
			Aliases: []SymbolAlias{{Language: "en", Labels: []string{"L"}}},
			Sources: []SymbolSource{{Source: "tgju", Key: "legacy_key", Currency: "IRT"}}}
		data, _ := json.Marshal(rec)
		if err := rdb.Set(ctx, catalogKey(symbol), data, 0).Err(); err != nil {
			t.Fatal(err)
		}
		if err := rdb.SAdd(ctx, catalogIndexKey, symbol).Err(); err != nil {
			t.Fatal(err)
		}
	}
	records, err := catalog.LoadAll(ctx)
	if err != nil || len(records) != 2 {
		t.Fatalf("LoadAll = %d err=%v", len(records), err)
	}
	catalog.backfillRawKeyClaims(ctx, records)
	owner, err := rdb.Get(ctx, rawKeyClaimKey("legacy_key")).Result()
	if err != nil || (owner != "legacy1" && owner != "legacy2") {
		t.Fatalf("backfill owner = %q err=%v, want one legacy sharer", owner, err)
	}
	// A new symbol cannot claim the carried-over key.
	late := SymbolRecord{Symbol: "late", Owner: "admin",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"L"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "legacy_key", Currency: "IRT"}}}
	if err := catalog.Create(ctx, late); !errors.Is(err, ErrRawKeyConflict) {
		t.Fatalf("create claiming carried-over key err = %v, want conflict", err)
	}
	// Both legacy sharers may still update keeping their key.
	for _, symbol := range []string{"legacy1", "legacy2"} {
		rec, _, _ := catalog.Get(ctx, symbol)
		rec.Aggregate = "max"
		if err := catalog.Update(ctx, rec); err != nil {
			t.Fatalf("legacy sharer %s update keeping its key: %v", symbol, err)
		}
	}
	// Deleting the claim owner releases the claim; the other sharer
	// then claims it on its next update.
	if err := catalog.Delete(ctx, owner); err != nil {
		t.Fatal(err)
	}
	if n, _ := rdb.Exists(ctx, rawKeyClaimKey("legacy_key")).Result(); n != 0 {
		t.Fatal("claim not released on owner delete")
	}
	other := "legacy1"
	if owner == "legacy1" {
		other = "legacy2"
	}
	rec, _, _ := catalog.Get(ctx, other)
	rec.Aggregate = "min"
	if err := catalog.Update(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if got, _ := rdb.Get(ctx, rawKeyClaimKey("legacy_key")).Result(); got != other {
		t.Fatalf("claim owner after sharer update = %q, want %q", got, other)
	}
}

// B2-P1-05 round 2: update without version on a versioned record is
// an explicit conflict and leaves the record untouched; legacy
// version-0 records may update without a version and become
// versioned; the admin handler surface rejects it too.
func TestRound2UpdateVersionMandatory(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	catalog := NewSymbolStore(rdb)
	rec := SymbolRecord{Symbol: "x", Owner: "admin",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"X"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "key_x", Currency: "IRT"}}}
	if err := catalog.Create(ctx, rec); err != nil {
		t.Fatal(err)
	}
	stored, _, _ := catalog.Get(ctx, "x")
	// Concurrent edit with the carried version wins (version 1 -> 2).
	edit := stored
	edit.Aliases = []SymbolAlias{{Language: "fa", Labels: []string{"ویرایش"}}}
	if err := catalog.Update(ctx, edit); err != nil {
		t.Fatal(err)
	}
	// Update without version must not silently overwrite it.
	noVersion := stored
	noVersion.Version = 0
	noVersion.Aliases = []SymbolAlias{{Language: "en", Labels: []string{"overwrite"}}}
	if err := catalog.Update(ctx, noVersion); !errors.Is(err, ErrSymbolConflict) {
		t.Fatalf("no-version update err = %v, want conflict", err)
	}
	after, _, _ := catalog.Get(ctx, "x")
	if after.Version != 2 || after.Aliases[0].Labels[0] != "ویرایش" {
		t.Fatalf("record after no-version update = %+v, want untouched version 2 edit", after)
	}
	// Admin handler: same rejection as an explicit bad request.
	svc := testServiceWithCatalog(t)
	svc.catalog = catalog
	if err := svc.refreshCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	body := catalogWriteJSON(t, noVersion)
	if _, err := svc.symbolUpdate(ctx, body); err == nil {
		t.Fatal("admin update without version on versioned record must fail")
	}
	// Legacy version-0 record: update without version succeeds once
	// and becomes versioned; the next no-version update conflicts.
	legacy := SymbolRecord{Symbol: "old",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"O"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "key_old", Currency: "IRT"}}}
	data, _ := json.Marshal(legacy)
	if err := rdb.Set(ctx, catalogKey("old"), data, 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.SAdd(ctx, catalogIndexKey, "old").Err(); err != nil {
		t.Fatal(err)
	}
	legacy.Aggregate = "max"
	if err := catalog.Update(ctx, legacy); err != nil {
		t.Fatalf("legacy no-version update: %v", err)
	}
	got, _, _ := catalog.Get(ctx, "old")
	if got.Version != 1 {
		t.Fatalf("legacy version after update = %d, want 1", got.Version)
	}
	legacy.Aggregate = "min"
	if err := catalog.Update(ctx, legacy); !errors.Is(err, ErrSymbolConflict) {
		t.Fatalf("second no-version update err = %v, want conflict", err)
	}
}

// B2-P1-02 round 2: invalid target is an explicit error in item and
// latest even when the quote unit is unknown; zero-price conversion
// keeps high/low/change via the rate factor.
func TestRound2InvalidTargetAndZeroPrice(t *testing.T) {
	ctx := context.Background()
	usd := SymbolRecord{Symbol: "usd", Sources: []SymbolSource{{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"}}}
	svc, _ := newTestServiceWithRedis(t, usd)
	ts := time.Now().Format("2006-01-02 15:04:05")
	if _, err := svc.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl": {Key: "price_dollar_rl", Price: 50000, Currency: "IRT", UpdatedAt: ts},
		"mystery_key":     {Key: "mystery_key", Price: 10, Currency: "", UpdatedAt: ts},
	}); err != nil {
		t.Fatal(err)
	}
	// item: unknown-unit quote + invalid target ZZZ = explicit error.
	if _, err := svc.item(ctx, []byte(`{"key":"mystery_key","currency":"ZZZ"}`)); err == nil {
		t.Fatal("item with unknown unit and invalid target ZZZ must error")
	}
	// item: unknown-unit quote + valid target stays unconverted.
	out, err := svc.item(ctx, []byte(`{"key":"mystery_key","currency":"USD"}`))
	if err != nil {
		t.Fatalf("item unknown unit valid target: %v", err)
	}
	var q Quote
	if err := json.Unmarshal(out, &q); err != nil || q.Price != 10 || q.Currency != "" {
		t.Fatalf("item unknown unit = %+v err=%v, want unconverted", q, err)
	}
	// latest: invalid target errors even though a quote unit is unknown.
	if _, err := svc.latest(ctx, []byte(`{"items":["mystery_key"],"currency":"ZZZ"}`)); err == nil {
		t.Fatal("latest with invalid target ZZZ must error")
	}
	// convertQuote bulk (strict=false) also errors on invalid target.
	if _, err := svc.convertQuote(ctx, Quote{Key: "mystery_key", Price: 10}, "ZZZ", false); err == nil {
		t.Fatal("bulk convertQuote with invalid target must error")
	}
	// Zero price: factor comes from rates (USD->IRT = 50000), so
	// high/low/change convert instead of being zeroed.
	zero := Quote{Key: "k", Price: 0, High: 110, Low: 90, Change: 5, ChangePct: 5, Currency: "USD"}
	converted, err := svc.convertQuote(ctx, zero, "IRT", true)
	if err != nil {
		t.Fatal(err)
	}
	if converted.Price != 0 || converted.High != 5500000 || converted.Low != 4500000 || converted.Change != 250000 || converted.ChangePct != 5 {
		t.Fatalf("zero-price converted = %+v, want high/low/change x50000 intact", converted)
	}
}

// B2-P1-14 round 2: missing/malformed/second-document seed file is
// an explicit error at load (seedCatalogIfEmpty turns it fatal on
// an empty catalog); a valid seed still loads.
func TestRound2SeedFileStrict(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadSeedFile(filepath.Join(dir, "missing.yaml")); err == nil {
		t.Fatal("missing seed file must error")
	}
	cases := map[string]string{
		"malformed.yaml": "symbols: [unclosed\n",
		"second.yaml":    "symbols: []\n---\nsymbols: []\n",
		"typo.yaml":      "symbols:\n  - symbol: USD\n    lable: typo\n",
		"empty.yaml":     "symbols: []\n",
	}
	for name, content := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadSeedFile(path); err == nil {
			t.Fatalf("%s must error", name)
		}
	}
	good := filepath.Join(dir, "good.yaml")
	if err := os.WriteFile(good, []byte("symbols:\n  - symbol: USD\n    label: دلار\n    sources:\n      - source: tgju\n        key: price_dollar_rl\n        currency: IRR\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	symbols, err := loadSeedFile(good)
	if err != nil || len(symbols) != 1 {
		t.Fatalf("good seed = %v err=%v", symbols, err)
	}
}

// B2-P2-01 precision: future activity beyond 5 minutes is degraded;
// +1 minute is within tolerance and healthy.
func TestRound2HealthFutureActivityTolerance(t *testing.T) {
	h := newHealthTracker(nil, testProviderIndex(time.Minute), nil)
	now := time.Now()
	if got := h.deriveStatus("p", healthSnapshot{LastActivity: now.Add(time.Minute)}); got != "healthy" {
		t.Fatalf("+1m future activity = %q, want healthy (within 5m tolerance)", got)
	}
	if got := h.deriveStatus("p", healthSnapshot{LastActivity: now.Add(6 * time.Minute)}); got != "degraded" {
		t.Fatalf("+6m future activity = %q, want degraded", got)
	}
}

// B2-P1-05 round 2 hardening: a stale claim (owner record deleted,
// or owner no longer uses the key — e.g. resurrected by a backfill
// from a pre-delete snapshot) never blocks a new claim; a live claim
// still does. A legacy sharer may also update through the admin
// handler keeping its shared key (carry-over), while newly claiming
// another symbol's key through the handler still fails.
func TestRound2StaleClaimAndLegacyAdminUpdate(t *testing.T) {
	ctx := context.Background()
	rdb := newTestRedis(t)
	catalog := NewSymbolStore(rdb)
	mk := func(symbol, key string) SymbolRecord {
		return SymbolRecord{Symbol: symbol, Owner: "admin",
			Aliases: []SymbolAlias{{Language: "en", Labels: []string{"S"}}},
			Sources: []SymbolSource{{Source: "tgju", Key: key, Currency: "IRT"}}}
	}
	// Stale claim: owner record does not exist.
	if err := rdb.Set(ctx, rawKeyClaimKey("ghost_key"), "ghost", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(ctx, mk("new1", "ghost_key")); err != nil {
		t.Fatalf("create over stale ghost claim: %v", err)
	}
	// Stale claim: owner exists but no longer uses the key.
	if err := catalog.Create(ctx, mk("owner1", "key_o1")); err != nil {
		t.Fatal(err)
	}
	if err := rdb.Set(ctx, rawKeyClaimKey("moved_key"), "owner1", 0).Err(); err != nil {
		t.Fatal(err)
	}
	if err := catalog.Create(ctx, mk("new2", "moved_key")); err != nil {
		t.Fatalf("create over stale moved claim: %v", err)
	}
	// Live claim still blocks.
	if err := catalog.Create(ctx, mk("new3", "key_o1")); !errors.Is(err, ErrRawKeyConflict) {
		t.Fatalf("create over live claim err = %v, want conflict", err)
	}
	// Backfill resurrection: snapshot taken, record deleted, backfill
	// re-claims; the resurrected claim must not block a new symbol.
	if err := catalog.Create(ctx, mk("gone", "gone_key")); err != nil {
		t.Fatal(err)
	}
	snapshot, err := catalog.LoadAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.Delete(ctx, "gone"); err != nil {
		t.Fatal(err)
	}
	catalog.backfillRawKeyClaims(ctx, snapshot)
	if err := catalog.Create(ctx, mk("new4", "gone_key")); err != nil {
		t.Fatalf("create over resurrected claim: %v", err)
	}
	// Legacy sharers through the admin handler.
	for _, symbol := range []string{"legacy1", "legacy2"} {
		rec := SymbolRecord{Symbol: symbol, Version: 3,
			Aliases: []SymbolAlias{{Language: "en", Labels: []string{"L"}}},
			Sources: []SymbolSource{{Source: "tgju", Key: "legacy_key", Currency: "IRT"}}}
		data, _ := json.Marshal(rec)
		if err := rdb.Set(ctx, catalogKey(symbol), data, 0).Err(); err != nil {
			t.Fatal(err)
		}
		if err := rdb.SAdd(ctx, catalogIndexKey, symbol).Err(); err != nil {
			t.Fatal(err)
		}
	}
	svc := testServiceWithCatalog(t)
	svc.catalog = catalog
	if err := svc.refreshCatalog(ctx); err != nil {
		t.Fatal(err)
	}
	keep := mk("legacy2", "legacy_key")
	keep.Version = 3
	keep.Aggregate = "max"
	if _, err := svc.symbolUpdate(ctx, catalogWriteJSON(t, keep)); err != nil {
		t.Fatalf("legacy sharer admin update keeping its key: %v", err)
	}
	steal := mk("legacy2", "key_o1")
	stored, _, _ := catalog.Get(ctx, "legacy2")
	steal.Version = stored.Version
	if _, err := svc.symbolUpdate(ctx, catalogWriteJSON(t, steal)); err == nil {
		t.Fatal("admin update newly claiming another symbol's key must fail")
	}
}
