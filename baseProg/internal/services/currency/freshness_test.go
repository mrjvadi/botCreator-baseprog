package currency

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
)

// gramRecord mirrors the dynamically built gram symbol
// (LAW-BASEPROG-CURRENCY-26): live binance first, hourly coinmarketcap
// second, priority aggregate, USD sources converted to IRT.
func gramRecord() SymbolRecord {
	return SymbolRecord{
		Symbol:    "gram",
		Aggregate: "priority",
		Sources: []SymbolSource{
			{Source: "binance", Key: "binance_gramusdt", Currency: "USD"},
			{Source: "coinmarketcap", Key: "coinmarketcap_gram", Currency: "USD"},
		},
	}
}

func setSeen(t *testing.T, s *Store, key string, unix int64) {
	t.Helper()
	redisKey, priceField, _ := s.redisLocation(key)
	if err := s.rdb.HSet(context.Background(), redisKey, seenField(priceField), strconv.FormatInt(unix, 10)).Err(); err != nil {
		t.Fatalf("set seen %s: %v", key, err)
	}
}

func seedGram(t *testing.T, c *converter, now time.Time) {
	t.Helper()
	ctx := context.Background()
	_, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_rl":    {Key: "price_dollar_rl", Price: 100000, Currency: "IRT", UpdatedAt: now.In(tehranLocation).Format("2006-01-02 15:04:05")},
		"binance_gramusdt":   {Key: "binance_gramusdt", Price: 2, Currency: "USD", UpdatedAt: now.Format("2006-01-02 15:04:05")},
		"coinmarketcap_gram": {Key: "coinmarketcap_gram", Price: 3, Currency: "USD", UpdatedAt: now.UTC().Add(-time.Hour).Format("2006-01-02 15:04:05")},
	})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	// The hourly source last confirmed an hour ago.
	setSeen(t, c.store, "coinmarketcap_gram", now.Add(-time.Hour).Unix())
}

// The gram defect: a fresh priority source beside an hourly one must
// read fresh — updated_at/age describe the contributing source, not the
// oldest timestamp among all sources.
func TestMoneyGateGramFreshPriorityBesideHourlySource(t *testing.T) {
	now := time.Now()
	c := testConverter(t, testUSDRecord(), gramRecord())
	seedGram(t, c, now)

	res, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now)
	if err != nil {
		t.Fatalf("aggregateAt money: %v", err)
	}
	if res.Price != 200000 {
		t.Errorf("price = %v, want 200000 (binance 2 USD x 100000 IRT)", res.Price)
	}
	if res.Stale || res.AgeSeconds == nil || *res.AgeSeconds > 60 {
		t.Errorf("stale=%v age=%v, want fresh with small age", res.Stale, res.AgeSeconds)
	}
	if res.UpdatedAt != now.Format("2006-01-02 15:04:05") {
		t.Errorf("updated_at = %q, want the contributing (binance) timestamp", res.UpdatedAt)
	}
	if res.EffectiveUpdatedAt == "" {
		t.Errorf("effective_updated_at must be set")
	}
}

func TestMoneyGateFailsClosed(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name   string
		mutate func(t *testing.T, c *converter)
	}{
		{"stale source", func(t *testing.T, c *converter) {
			setSeen(t, c.store, "binance_gramusdt", now.Add(-10*time.Minute).Unix())
		}},
		{"unknown age", func(t *testing.T, c *converter) {
			redisKey, priceField, _ := c.store.redisLocation("binance_gramusdt")
			c.store.rdb.HDel(context.Background(), redisKey, seenField(priceField))
			// Blob still carries received_at from the seed write; clear it
			// too by rewriting the blob without it.
			q, _, _ := c.store.Get(context.Background(), "binance_gramusdt")
			q.ReceivedAt = 0
			blob := []byte(`{"key":"binance_gramusdt","price":2,"high":0,"low":0,"change":0,"change_pct":0,"updated_at":"` + q.UpdatedAt + `","currency":"USD"}`)
			_, _, jsonField := c.store.redisLocation("binance_gramusdt")
			c.store.rdb.HSet(context.Background(), redisKey, jsonField, blob)
		}},
		{"stale conversion rate", func(t *testing.T, c *converter) {
			setSeen(t, c.store, "price_dollar_rl", now.Add(-10*time.Minute).Unix())
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testConverter(t, testUSDRecord(), gramRecord())
			seedGram(t, c, now)
			tc.mutate(t, c)
			if _, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("err = %v, want fail-closed ErrNotFound", err)
			}
		})
	}
}

func TestMoneyGateRejectsFutureMissingAndInvalid(t *testing.T) {
	now := time.Now()
	for name, q := range map[string]Quote{
		"future":  {Key: "binance_gramusdt", Price: 2, Currency: "USD", UpdatedAt: now.Add(time.Hour).Format("2006-01-02 15:04:05")},
		"missing": {Key: "binance_gramusdt", Price: 2, Currency: "USD", UpdatedAt: ""},
		"invalid": {Key: "binance_gramusdt", Price: 2, Currency: "USD", UpdatedAt: now.Format("2006-01-02 15:04:05"), Quality: "invalid", QualityReason: "future_timestamp"},
	} {
		t.Run(name, func(t *testing.T) {
			c := testConverter(t, testUSDRecord(), gramRecord())
			seedGram(t, c, now)
			if _, err := c.store.UpsertAll(context.Background(), map[string]Quote{"binance_gramusdt": q}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("err = %v, want fail-closed ErrNotFound", err)
			}
			// Public read still answers, labelled stale or not, never error.
			if _, err := c.aggregate(context.Background(), gramRecord(), "IRT"); err != nil {
				t.Fatalf("public aggregate: %v", err)
			}
		})
	}
}

func TestMoneyGateNoDataFailsClosedAndPublicReportsStale(t *testing.T) {
	now := time.Now()
	c := testConverter(t, testUSDRecord(), gramRecord())
	if _, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("no data err = %v, want ErrNotFound", err)
	}
	seedGram(t, c, now)
	setSeen(t, c.store, "binance_gramusdt", now.Add(-time.Hour).Unix())
	setSeen(t, c.store, "price_dollar_rl", now.Add(-time.Hour).Unix())
	res, err := c.aggregate(context.Background(), gramRecord(), "IRT")
	if err != nil {
		t.Fatalf("public aggregate: %v", err)
	}
	if !res.Stale || res.AgeSeconds == nil || *res.AgeSeconds < 3500 {
		t.Errorf("stale=%v age=%v, want stale with ~3600s age", res.Stale, res.AgeSeconds)
	}
}

// An unchanged price refreshes only the seen marker (and the hash TTL),
// which is what keeps a quiet market's confirmed price fresh without
// rewriting the full JSON blob per tick.
func TestUnchangedPriceRefreshesSeenAndTTL(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q := map[string]Quote{"k": {Key: "k", Price: 1, UpdatedAt: "2026-12-31 13:00:00"}}
	if _, err := s.UpsertAll(ctx, q); err != nil {
		t.Fatal(err)
	}
	setSeen(t, s, "k", time.Now().Add(-time.Hour).Unix())
	changed, err := s.UpsertAll(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 0 {
		t.Fatalf("unchanged price reported changed: %v", changed)
	}
	got, ok, err := s.Get(ctx, "k")
	if err != nil || !ok {
		t.Fatalf("Get: %v %v", ok, err)
	}
	if age := time.Now().Unix() - got.ReceivedAt; age > 60 {
		t.Errorf("received_at age = %ds, want refreshed by unchanged delivery", age)
	}
	redisKey, _, _ := s.redisLocation("k")
	ttl, err := s.rdb.TTL(ctx, redisKey).Result()
	if err != nil || ttl <= 0 || ttl > quoteHashTTL {
		t.Errorf("hash TTL = %v (%v), want within %v", ttl, err, quoteHashTTL)
	}
}

// History writes fold into one minute candle document per key.
func TestMinuteHistoryModelShape(t *testing.T) {
	now := time.Date(2026, 12, 31, 13, 5, 42, 0, time.UTC)
	m := minuteHistoryModel(historyKindRaw, "binance_gramusdt", 2.5, 0, 0, "2026-12-31 13:05:42", now)
	um, ok := m.(*mongo.UpdateOneModel)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	filter, _ := um.Filter.(bson.M)
	if id, _ := filter["_id"].(string); !strings.HasPrefix(id, "1m|2026-12-31T13:05:00Z|raw|binance_gramusdt") {
		t.Errorf("filter _id = %v", filter["_id"])
	}
	update, _ := um.Update.(bson.M)
	inc, _ := update["$inc"].(bson.M)
	if inc["count"] != int64(1) {
		t.Errorf("$inc = %v", inc)
	}
	setOnInsert, _ := update["$setOnInsert"].(bson.M)
	if setOnInsert["granularity"] != historyGranMinute || setOnInsert["open"] != 2.5 {
		t.Errorf("$setOnInsert = %v", setOnInsert)
	}
	if exp, _ := setOnInsert["expires_at"].(time.Time); !exp.Equal(now.Truncate(time.Minute).Add(historyMaxRetention)) {
		t.Errorf("expires_at = %v", exp)
	}
	max, _ := update["$max"].(bson.M)
	min, _ := update["$min"].(bson.M)
	if max["high"] != 2.5 || min["low"] != 2.5 {
		t.Errorf("high/low extremes = %v %v, want price when source sends 0", max, min)
	}
}

// The first rollup write already carries the merged_srcs marker for its
// source tier, and a different tier merges in exactly once via the
// marker — so a crash between write/merge and delete cannot
// double-count on re-run (LAW-BASEPROG-CURRENCY-19/30).
func TestMergeRollupModelShape(t *testing.T) {
	doc := newRollupDoc("k", historyKindRaw, historyGranHour, time.Date(2026, 12, 31, 13, 0, 0, 0, time.UTC),
		ohlc{Open: 10, High: 12, Low: 9, Close: 11, Count: 30}, "")
	if len(doc.MergedSrcs) != 1 || doc.MergedSrcs[0] != "tick" {
		t.Fatalf("first-write merged_srcs = %v, want [tick]", doc.MergedSrcs)
	}
	if !hasMergedSrc(doc.MergedSrcs, "") || hasMergedSrc(doc.MergedSrcs, historyGranMinute) {
		t.Fatalf("hasMergedSrc(%v) wrong for tick/1m", doc.MergedSrcs)
	}
	m := mergeRollupModel(doc, historyGranMinute)
	um, ok := m.(*mongo.UpdateOneModel)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	filter, _ := um.Filter.(bson.M)
	if filter["_id"] != doc.ID {
		t.Errorf("filter = %v", filter)
	}
	nin, _ := filter["merged_srcs"].(bson.M)
	if nin == nil || len(nin["$nin"].(bson.A)) != 1 || nin["$nin"].(bson.A)[0] != historyGranMinute {
		t.Errorf("merge filter must exclude already-merged 1m: %v", filter)
	}
	if _, ok := um.Update.(mongo.Pipeline); !ok {
		t.Errorf("update type %T, want aggregation pipeline", um.Update)
	}
	if doc.ExpiresAt.IsZero() {
		t.Errorf("rollup doc must carry expires_at for the TTL index")
	}
}

// A huge max_age_seconds must be an explicit bad request, never an
// overflowed negative duration that silently disables the money gate.
func TestMaxAgeSecondsOverflowRejected(t *testing.T) {
	if d, err := maxAgeDuration(300); err != nil || d != 5*time.Minute {
		t.Fatalf("maxAgeDuration(300) = %v, %v", d, err)
	}
	if d, err := maxAgeDuration(flexibleInt(math.MaxInt64 / int64(time.Second))); err != nil || d <= 0 {
		t.Fatalf("boundary maxAgeDuration = %v, %v, want positive", d, err)
	}
	for _, v := range []flexibleInt{-1, flexibleInt(math.MaxInt64), flexibleInt(math.MaxInt64/int64(time.Second) + 1)} {
		if _, err := maxAgeDuration(v); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("maxAgeDuration(%d) err = %v, want ErrBadRequest", int64(v), err)
		}
	}
	svc := testServiceWithRecords(t, gramRecord())
	_, err := svc.symbol(context.Background(), []byte(`{"symbol":"gram","max_age_seconds":9223372036854775807}`))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("symbol huge max_age_seconds err = %v, want ErrBadRequest", err)
	}
}

// One conversion source with unknown age makes the conversion age
// unknown in public reads, even when another source's age is known;
// the money path simply excludes the unknown source.
func TestConversionAgeUnknownWhenOneSourceUnknown(t *testing.T) {
	now := time.Now()
	usd := SymbolRecord{Symbol: "usd", Sources: []SymbolSource{
		{Source: "tgju", Key: "price_dollar_rl", Currency: "IRT"},
		{Source: "other", Key: "price_dollar_other", Currency: "IRT"},
	}}
	c := testConverter(t, usd, gramRecord())
	seedGram(t, c, now)
	ctx := context.Background()
	if _, err := c.store.UpsertAll(ctx, map[string]Quote{
		"price_dollar_other": {Key: "price_dollar_other", Price: 100000, Currency: "IRT", UpdatedAt: now.Format("2006-01-02 15:04:05")},
	}); err != nil {
		t.Fatal(err)
	}
	redisKey, priceField, _ := c.store.redisLocation("price_dollar_other")
	if err := c.store.rdb.HDel(ctx, redisKey, seenField(priceField)).Err(); err != nil {
		t.Fatal(err)
	}
	if _, seen, _, err := c.rateToIRTAt(ctx, "USD", 0, now); err != nil || seen != -1 {
		t.Fatalf("rateToIRTAt seen = %d, %v; want -1 (unknown), nil", seen, err)
	}
	res, err := c.aggregate(ctx, gramRecord(), "IRT")
	if err != nil {
		t.Fatal(err)
	}
	if res.AgeSeconds != nil || !res.Stale {
		t.Errorf("public age=%v stale=%v, want unknown age and stale", res.AgeSeconds, res.Stale)
	}
	if _, err := c.aggregateAt(ctx, gramRecord(), "IRT", 5*time.Minute, now); err != nil {
		t.Errorf("money path must exclude the unknown conversion source and still price: %v", err)
	}
}

// A received-at marker implausibly in the future is not age zero: the
// money gate rejects it and public reads report unknown age.
func TestFutureSeenRejectedMoneyAndUnknownPublic(t *testing.T) {
	now := time.Now()
	t.Run("source", func(t *testing.T) {
		c := testConverter(t, testUSDRecord(), gramRecord())
		seedGram(t, c, now)
		setSeen(t, c.store, "binance_gramusdt", now.Add(time.Hour).Unix())
		if _, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("money err = %v, want fail-closed ErrNotFound", err)
		}
		res, err := c.aggregate(context.Background(), gramRecord(), "IRT")
		if err != nil {
			t.Fatal(err)
		}
		if res.AgeSeconds != nil || !res.Stale {
			t.Errorf("public age=%v stale=%v, want unknown age (not 0) and stale", res.AgeSeconds, res.Stale)
		}
	})
	t.Run("conversion", func(t *testing.T) {
		c := testConverter(t, testUSDRecord(), gramRecord())
		seedGram(t, c, now)
		setSeen(t, c.store, "price_dollar_rl", now.Add(time.Hour).Unix())
		if _, err := c.aggregateAt(context.Background(), gramRecord(), "IRT", 5*time.Minute, now); err == nil {
			t.Fatalf("money path accepted a future conversion seen marker")
		}
		res, err := c.aggregate(context.Background(), gramRecord(), "IRT")
		if err != nil {
			t.Fatal(err)
		}
		if res.AgeSeconds != nil || !res.Stale {
			t.Errorf("public age=%v stale=%v, want unknown age (not 0) and stale", res.AgeSeconds, res.Stale)
		}
	})
}

// The keys set heals on an unchanged delivery (SADD every time), and
// the Lua TTL comes from the Go constant, not a hardcoded copy.
func TestKeysSetHealsOnUnchangedDeliveryAndTTL(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q := map[string]Quote{"k": {Key: "k", Price: 1}}
	if _, err := s.UpsertAll(ctx, q); err != nil {
		t.Fatal(err)
	}
	if err := s.rdb.SRem(ctx, keysSetKey, "k").Err(); err != nil {
		t.Fatal(err)
	}
	if keys, _ := s.Keys(ctx); len(keys) != 0 {
		t.Fatalf("keys after SRem = %v", keys)
	}
	changed, err := s.UpsertAll(ctx, q)
	if err != nil || len(changed) != 0 {
		t.Fatalf("unchanged upsert changed=%v err=%v", changed, err)
	}
	if keys, _ := s.Keys(ctx); len(keys) != 1 || keys[0] != "k" {
		t.Fatalf("keys set did not heal on unchanged delivery: %v", keys)
	}
	if strings.Contains(upsertScriptSrc, "2592000") || !strings.Contains(upsertScriptSrc, "'EXPIRE', key, ttl") {
		t.Errorf("Lua TTL must come from the passed quoteHashTTL argument, not a hardcoded literal")
	}
	redisKey, _, _ := s.redisLocation("k")
	ttl, err := s.rdb.TTL(ctx, redisKey).Result()
	if err != nil || ttl <= quoteHashTTL-time.Minute || ttl > quoteHashTTL {
		t.Errorf("hash TTL = %v (%v), want ~%v", ttl, err, quoteHashTTL)
	}
}

// Law 30 exception: changed metadata at the same price rewrites the
// stored blob (so quality invalid lands) but is not a price change.
func TestMetadataChangeAtSamePriceLandsWithoutChangeReport(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, err := s.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 1}}); err != nil {
		t.Fatal(err)
	}
	changed, err := s.UpsertAll(ctx, map[string]Quote{"k": {Key: "k", Price: 1, Quality: "invalid", QualityReason: "future_timestamp"}})
	if err != nil || len(changed) != 0 {
		t.Fatalf("metadata-only upsert changed=%v err=%v", changed, err)
	}
	got, ok, err := s.Get(ctx, "k")
	if err != nil || !ok || got.Quality != "invalid" {
		t.Fatalf("stored quote = %+v ok=%v err=%v, want quality invalid landed", got, ok, err)
	}
}
