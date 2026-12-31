package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baseprog/internal/core"
)

// Apparent freshness (LAW-BASEPROG-CURRENCY-32 / B2-P0-02): no internal
// rewrite — carry-over, reassert, derived — may advance the confirmation
// marker, and the money gate must reject the result at max_age 300s.

func TestCarryOverPreservesConfirmationAndMoneyGateRejects(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	c := testConverter(t, testUSDRecord(), gramRecord())
	seedGram(t, c, now)
	// The binance quote was really confirmed an hour ago; a catalog
	// carry-over rewrites it into its new location.
	old, ok, err := c.store.Get(ctx, "binance_gramusdt")
	if err != nil || !ok {
		t.Fatalf("get: %v %v", ok, err)
	}
	old.ReceivedAt = now.Add(-time.Hour).Unix()
	// Carry-over lands in a location with no confirmation yet (the
	// catalog just claimed the key): clear the marker to model that.
	redisKey, priceField, _ := c.store.redisLocation("binance_gramusdt")
	c.store.rdb.HDel(ctx, redisKey, seenField(priceField))
	if _, err := c.store.UpsertPreserving(ctx, map[string]Quote{"binance_gramusdt": old}); err != nil {
		t.Fatal(err)
	}
	got, _, _ := c.store.Get(ctx, "binance_gramusdt")
	if got.ReceivedAt != old.ReceivedAt {
		t.Fatalf("carry-over advanced confirmation: got %d want %d", got.ReceivedAt, old.ReceivedAt)
	}
	if _, err := c.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("money gate err = %v, want fail-closed ErrNotFound for carried-over stale quote", err)
	}
}

func TestPreservingUnknownAgeStaysUnknownAndNeverRegresses(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	// Unknown-age preserving write: seen stays 0, not now.
	if _, err := s.UpsertPreserving(ctx, map[string]Quote{
		"k": {Key: "k", Price: 1, UpdatedAt: derivedUpdatedAt(0)},
	}); err != nil {
		t.Fatal(err)
	}
	got, ok, _ := s.Get(ctx, "k")
	if !ok || got.ReceivedAt != 0 || got.UpdatedAt != "" {
		t.Fatalf("unknown-age preserving write = %+v, want seen 0 and empty timestamp", got)
	}
	// A preserving rewrite older than the stored confirmation is skipped.
	if _, err := s.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 2, UpdatedAt: "2026-12-31 13:00:00"}}); err != nil {
		t.Fatal(err)
	}
	fresh, _, _ := s.Get(ctx, "k")
	stale := Quote{Key: "k", Price: 1, UpdatedAt: "2026-12-31 12:00:00", ReceivedAt: fresh.ReceivedAt - 3600}
	changed, err := s.UpsertPreserving(ctx, map[string]Quote{"k": stale})
	if err != nil || len(changed) != 0 {
		t.Fatalf("stale preserving rewrite changed=%v err=%v, want skipped", changed, err)
	}
	got, _, _ = s.Get(ctx, "k")
	if got.Price != 2 || got.ReceivedAt != fresh.ReceivedAt {
		t.Fatalf("stored quote regressed: %+v", got)
	}
	// TTL is the remainder from confirmation, not a fresh 30 days.
	redisKey, _, _ := s.redisLocation("k")
	if _, err := s.UpsertPreserving(ctx, map[string]Quote{
		"k2": {Key: "k2", Price: 1, ReceivedAt: time.Now().Add(-10 * 24 * time.Hour).Unix()},
	}); err != nil {
		t.Fatal(err)
	}
	redisKey2, _, _ := s.redisLocation("k2")
	ttl, err := s.rdb.TTL(ctx, redisKey2).Result()
	if err != nil || ttl <= 19*24*time.Hour || ttl > 20*24*time.Hour+time.Minute {
		t.Errorf("preserving TTL = %v (%v), want ~20d remainder, hash %s", ttl, err, redisKey)
	}
}

func TestBiquoteReassertPreservesConfirmation(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	a := &biquoteWSAgent{store: store, symbols: []string{"XAUUSD", "UKOIL", "USOIL"}}
	a.handleMessage(ctx, []byte(`{"type":1,"target":"ReceiveTick","arguments":[{"symbol":"UKOIL","mid":80}]}`+"\x1e"))
	first, ok, err := store.Get(ctx, "biquote_ukoil")
	if err != nil || !ok || first.ReceivedAt == 0 {
		t.Fatalf("tick stored = %+v ok=%v err=%v", first, ok, err)
	}
	// Age the remembered quote an hour, then reassert: the marker must
	// stay an hour old, not jump to now.
	a.mu.Lock()
	q := a.latest["biquote_ukoil"]
	q.ReceivedAt = time.Now().Add(-time.Hour).Unix()
	a.latest["biquote_ukoil"] = q
	quotes := map[string]Quote{"biquote_ukoil": q}
	a.mu.Unlock()
	// The reassert target location has no confirmation yet (catalog
	// claim moved where the store looks): clear the marker first.
	redisKey, priceField, _ := store.redisLocation("biquote_ukoil")
	store.rdb.HDel(ctx, redisKey, seenField(priceField))
	a.write(ctx, quotes, true)
	got, _, _ := store.Get(ctx, "biquote_ukoil")
	if got.ReceivedAt != q.ReceivedAt {
		t.Fatalf("reassert advanced confirmation: got %d want %d", got.ReceivedAt, q.ReceivedAt)
	}
	if quoteFreshForMoney("biquote", got, 5*time.Minute, time.Now()) {
		t.Fatal("reasserted hour-old quote passed the money gate")
	}
}

func TestDerivedQuotesInheritOldestInput(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	svc := testServiceWithRecords(t, SymbolRecord{
		Symbol:  "tether",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"Tether"}}},
		Sources: []SymbolSource{{Source: "wallex", Key: "wallex_usdttmn", Currency: "IRT"}},
	})
	store := svc.store
	// Tether fresh, peg an hour old: derived must be an hour old.
	if _, err := store.UpsertAll(ctx, map[string]Quote{
		"wallex_usdttmn": {Key: "wallex_usdttmn", Price: 100000, Currency: "IRT", UpdatedAt: now.Format("2006-01-02 15:04:05")},
		usdtUSDPegKey:    {Key: usdtUSDPegKey, Price: 0.99, Currency: "USD", UpdatedAt: now.Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatal(err)
	}
	setSeen(t, store, usdtUSDPegKey, now.Add(-time.Hour).Unix())
	pegAgent := &usdtPegAdjustAgent{svc: svc, store: store}
	batch, _ := json.Marshal(map[string]Quote{usdtUSDPegKey: {Price: 0.99}})
	pegAgent.handleUpdate(ctx, batch)
	derived, ok, err := store.Get(ctx, "wallex_usdttmn_usdadj")
	if err != nil || !ok {
		t.Fatalf("derived missing: %v %v", ok, err)
	}
	if age := now.Unix() - derived.ReceivedAt; age < 3500 {
		t.Fatalf("derived age = %ds, want ~3600 (oldest input)", age)
	}
	if quoteFreshForMoney("usdt-peg-adjust", derived, 5*time.Minute, now) {
		t.Fatal("derived quote with stale input passed the money gate")
	}

	// Fiat inversion inherits its single input.
	if _, err := store.UpsertAll(ctx, map[string]Quote{
		"binance_usdttry": {Key: "binance_usdttry", Price: 34, Currency: "TRY", UpdatedAt: now.Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatal(err)
	}
	setSeen(t, store, "binance_usdttry", now.Add(-time.Hour).Unix())
	fiatAgent := &fiatRateAgent{store: store}
	batch, _ = json.Marshal(map[string]Quote{"binance_usdttry": {Price: 34}})
	fiatAgent.handleUpdate(ctx, batch)
	derived, ok, err = store.Get(ctx, "binance_try_usd")
	if err != nil || !ok {
		t.Fatalf("fiat derived missing: %v %v", ok, err)
	}
	if age := now.Unix() - derived.ReceivedAt; age < 3500 {
		t.Fatalf("fiat derived age = %ds, want ~3600", age)
	}

	// Unknown input age makes the derived age unknown, never fresh.
	if got := oldestConfirmation(Quote{ReceivedAt: now.Unix()}, Quote{ReceivedAt: 0}); got != 0 {
		t.Fatalf("oldestConfirmation with unknown input = %d, want 0", got)
	}
	if derivedUpdatedAt(0) != "" {
		t.Fatal("unknown derived timestamp must be empty")
	}
}

// B2-P1-07: NaN/Inf never land, and one bad quote does not kill its batch.
func TestNonFiniteQuotesDroppedBatchSurvives(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	changed, err := s.UpsertAll(ctx, map[string]Quote{
		"good":     {Key: "good", Price: 1},
		"nan":      {Key: "nan", Price: math.NaN()},
		"inf":      {Key: "inf", Price: math.Inf(1)},
		"neginf":   {Key: "neginf", Price: math.Inf(-1)},
		"badfield": {Key: "badfield", Price: 1, High: math.NaN()},
		"zero":     {Key: "zero", Price: 0},
	})
	if err != nil {
		t.Fatalf("batch with non-finite quotes errored: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("changed = %v, want only the good quote", changed)
	}
	for _, key := range []string{"nan", "inf", "neginf", "badfield", "zero"} {
		if _, ok, _ := s.Get(ctx, key); ok {
			t.Errorf("non-finite/non-positive quote %q was stored", key)
		}
	}
	// Quality boundary drops them too, and tgju's parser rejects the
	// textual forms ParseFloat would otherwise accept.
	out := applyQuality(ctx, s, "tgju", map[string]Quote{
		"a": {Key: "a", Price: math.NaN(), UpdatedAt: "2026-12-31 13:00:00"},
		"b": {Key: "b", Price: 2, ChangePct: math.Inf(1), UpdatedAt: "2026-12-31 13:00:00"},
		"c": {Key: "c", Price: 3, UpdatedAt: "2026-12-31 13:00:00"},
	}, qualityConfig{futureSkew: 5 * time.Minute, jumpPct: 20})
	if len(out) != 1 {
		t.Fatalf("applyQuality survivors = %v, want only c", out)
	}
	for _, text := range []string{"NaN", "+Inf", "-Inf", "Inf"} {
		if _, ok := parseNumber(text); ok {
			t.Errorf("parseNumber(%q) accepted", text)
		}
	}
}

// B2-P1-08: a non-contributing source's conversion rate age must not
// age the result.
func TestNonContributingConversionAgeIgnored(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	sym := SymbolRecord{
		Symbol: "thing", Aggregate: "priority",
		Sources: []SymbolSource{
			{Source: "wallex", Key: "wallex_thing", Currency: "IRT"},
			{Source: "binance", Key: "binance_thingusdt", Currency: "USD"},
		},
	}
	c := testConverter(t, testUSDRecord(), sym)
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl":   {Key: "price_dollar_rl", Price: 100000, Currency: "IRT", UpdatedAt: now.In(tehranLocation).Format("2006-01-02 15:04:05")},
		"wallex_thing":      {Key: "wallex_thing", Price: 50000, Currency: "IRT", UpdatedAt: now.Format("2006-01-02 15:04:05")},
		"binance_thingusdt": {Key: "binance_thingusdt", Price: 1, Currency: "USD", UpdatedAt: now.Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatal(err)
	}
	// The USD conversion rate is an hour old and the binance quote too,
	// but priority picks the fresh IRT source: age must be fresh/known.
	setSeen(t, c.store, "price_dollar_rl", now.Add(-time.Hour).Unix())
	setSeen(t, c.store, "binance_thingusdt", now.Add(-time.Hour).Unix())
	res, err := c.aggregateAt(ctx, sym, "IRT", 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Price != 50000 || res.Stale || res.AgeSeconds == nil || *res.AgeSeconds > 60 {
		t.Fatalf("res = %+v, want fresh 50000 from the IRT source", res)
	}
}

// Warning quality and stale/disabled provider health fail the money
// gate closed (court decision 5, B2-P1-01 money half).
func TestMoneyGateRejectsWarningAndUnhealthyProvider(t *testing.T) {
	ctx := context.Background()
	now := time.Now()
	c := testConverter(t, testUSDRecord(), gramRecord())
	seedGram(t, c, now)
	q, _, _ := c.store.Get(ctx, "binance_gramusdt")
	q.Quality, q.QualityReason = "warning", "jump_threshold_exceeded"
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{"binance_gramusdt": q}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("warning quote money err = %v, want fail-closed", err)
	}

	// Tracked provider with no health activity (offline) or disabled.
	c2 := testConverter(t, testUSDRecord(), gramRecord())
	seedGram(t, c2, now)
	c2.providers = newProviderIndex([]Provider{
		{ID: "binance", Kind: "ws", Enabled: true, PollInterval: time.Minute},
		{ID: "tgju", Kind: "poll", Enabled: true, PollInterval: time.Minute},
	})
	c2.health = newHealthTracker(c2.store.rdb, c2.providers, nil)
	if _, err := c2.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); err == nil {
		t.Fatal("money gate accepted a quote from an offline tracked provider")
	}
	c2.health.record(ctx, "binance", true, 0, "")
	c2.health.record(ctx, "tgju", true, 0, "")
	if _, err := c2.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); err != nil {
		t.Fatalf("healthy tracked providers rejected: %v", err)
	}
	c2.providers = newProviderIndex([]Provider{
		{ID: "binance", Kind: "ws", Enabled: false, PollInterval: time.Minute},
		{ID: "tgju", Kind: "poll", Enabled: true, PollInterval: time.Minute},
	})
	if _, err := c2.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); err == nil {
		t.Fatal("money gate accepted a quote from a disabled provider")
	}
}

// B2-P1-09: credentials never reach last_error, the socket URL escapes
// its token, and the CMC key never crosses a redirect host.
func TestErrorSanitizationAndTokenHandling(t *testing.T) {
	raw := "dial wss://example.invalid/hub?id=SECRETTOKEN123 failed token=abc123 Authorization=Bearer xyz"
	clean := sanitizeErrorText(raw)
	for _, secret := range []string{"SECRETTOKEN123", "abc123", "xyz"} {
		if strings.Contains(clean, secret) {
			t.Fatalf("sanitized error still contains %q: %s", secret, clean)
		}
	}
	if long := sanitizeErrorText(strings.Repeat("x", 5000)); len(long) > maxStoredErrorLen+4 {
		t.Fatalf("sanitized error length = %d, want capped", len(long))
	}
	if got := biquoteSocketURL("https://example.invalid/hub", "a+b&c=d"); !strings.HasSuffix(got, "?id=a%2Bb%26c%3Dd") {
		t.Fatalf("socket URL token not escaped: %s", got)
	}

	var leaked string
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		leaked = r.Header.Get("X-CMC_PRO_API_KEY")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":{"error_code":0},"data":[]}`)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer source.Close()
	client := &coinmarketcapClient{url: source.URL, apiKey: "test-key-not-real", http: &http.Client{Timeout: 5 * time.Second}}
	if _, err := client.fetchAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if leaked != "" {
		t.Fatal("CMC API key leaked across a cross-host redirect")
	}
}

// B2-P1-11 (partial): the keys set prunes expired members and
// fetched_at is TTL-bounded.
func TestKeysPruningAndFetchedAtTTL(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, err := s.UpsertAll(ctx, map[string]Quote{"alive": {Key: "alive", Price: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.rdb.SAdd(ctx, keysSetKey, "ghost").Err(); err != nil {
		t.Fatal(err)
	}
	keys, err := s.Keys(ctx)
	if err != nil || len(keys) != 1 || keys[0] != "alive" {
		t.Fatalf("keys = %v err=%v, want [alive] after pruning ghost", keys, err)
	}
	if isMember, _ := s.rdb.SIsMember(ctx, keysSetKey, "ghost").Result(); isMember {
		t.Fatal("ghost key was not pruned from the set")
	}
	ttl, err := s.rdb.TTL(ctx, "currency:fetched_at").Result()
	if err != nil || ttl <= 0 || ttl > quoteHashTTL {
		t.Fatalf("fetched_at TTL = %v (%v), want bounded", ttl, err)
	}
}

// B2-P1-13: large batches publish in bounded chunks and publish
// failures are reported to the caller path (logged), not swallowed.
func TestPublishChunkingAndErrorVisibility(t *testing.T) {
	changed := make(map[string]Quote, 1000)
	for i := 0; i < 1000; i++ {
		key := fmt.Sprintf("k%04d", i)
		changed[key] = Quote{Key: key, Price: 1}
	}
	var sizes []int
	publish := func(subject string, data []byte) error {
		var m map[string]Quote
		if err := json.Unmarshal(data, &m); err != nil {
			return err
		}
		sizes = append(sizes, len(m))
		return nil
	}
	publishChanged(publish, changed)
	if len(sizes) != 5 {
		t.Fatalf("chunks = %v, want 5 chunks of %d", sizes, maxQuotesPerPublish)
	}
	for _, n := range sizes {
		if n > maxQuotesPerPublish {
			t.Fatalf("chunk size %d exceeds bound %d", n, maxQuotesPerPublish)
		}
	}
	calls := 0
	failing := func(subject string, data []byte) error {
		calls++
		return errors.New("bus down")
	}
	publishChanged(failing, changed) // must not panic; failures are logged per chunk
	if calls != 5 {
		t.Fatalf("failing publisher calls = %d, want every chunk attempted", calls)
	}
}

// Catalog writes require reason+confirm and bounded records; a real
// rollup requires reason+confirm (actor/audit live in natsapi).
func TestCatalogWriteGuardAndRollupConfirm(t *testing.T) {
	ctx := context.Background()
	svc := testServiceWithCatalog(t)
	rec := SymbolRecord{
		Symbol:  "bitcoin",
		Aliases: []SymbolAlias{{Language: "en", Labels: []string{"Bitcoin"}}},
		Sources: []SymbolSource{{Source: "tgju", Key: "crypto-bitcoin", Currency: "USD"}},
	}
	for name, body := range map[string][]byte{
		"no guard":   mustJSON(t, rec),
		"no confirm": mustJSON(t, catalogWriteBody{SymbolRecord: rec, Reason: "x"}),
		"no reason":  mustJSON(t, catalogWriteBody{SymbolRecord: rec, Confirm: true}),
	} {
		if _, err := svc.symbolCreate(ctx, body); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want ErrBadRequest", name, err)
		}
	}
	if _, ok := svc.symbolIndexSnapshot().find("bitcoin"); ok {
		t.Fatal("catalog write landed without reason/confirm")
	}
	// Oversized/duplicate records are rejected by validation.
	big := rec
	for i := 0; i < 17; i++ {
		big.Sources = append(big.Sources, SymbolSource{Source: fmt.Sprintf("s%d", i), Key: fmt.Sprintf("k%d", i), Currency: "USD"})
	}
	if _, err := validateSymbol(big); err == nil {
		t.Fatal("17-source record accepted")
	}
	dup := rec
	dup.Sources = append(dup.Sources, SymbolSource{Source: "tgju", Key: "other", Currency: "USD"})
	if _, err := validateSymbol(dup); err == nil {
		t.Fatal("duplicate-source record accepted")
	}

	svc.rollup = &historyRoller{}
	if _, err := svc.historyRollup(ctx, []byte(`{"dry_run":false,"reason":"cleanup"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("real rollup without confirm err = %v, want ErrBadRequest", err)
	}
	if _, err := svc.historyRollup(ctx, []byte(`{"dry_run":false,"confirm":true}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("real rollup without reason err = %v, want ErrBadRequest", err)
	}
}

// B2-P1-10/14 (partial): sensitive slugs are quarantined from the auto
// catalog and gram is seeded curated when absent, never overwritten.
func TestQuarantineAndGramSeed(t *testing.T) {
	for _, slug := range []string{"gram", "usd", "eur", "irt", "gold", "copper", "bitcoin"} {
		if !quarantinedCryptoSlug(slug) {
			t.Errorf("slug %q not quarantined", slug)
		}
	}
	if quarantinedCryptoSlug("solana") {
		t.Error("ordinary coin slug quarantined")
	}
	ctx := context.Background()
	catalog := NewSymbolStore(newTestRedis(t))
	records := ensureGramSymbol(catalog, nil)
	if len(records) != 1 || records[0].Symbol != "gram" || records[0].Sources[0].Key != "binance_gramusdt" {
		t.Fatalf("gram seed = %+v", records)
	}
	again := ensureGramSymbol(catalog, records)
	if len(again) != 1 {
		t.Fatalf("gram seed duplicated: %+v", again)
	}
	if _, ok, err := catalog.Get(ctx, "gram"); err != nil || !ok {
		t.Fatalf("gram not persisted: ok=%v err=%v", ok, err)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
