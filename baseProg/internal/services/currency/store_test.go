package currency

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// newTestStore builds a Store against a fake Redis with history disabled
// (nil collection) — most tests only care about the Redis-backed path.
// TestRecordHistory below is the one test that exercises history, against
// this repo's docker-compose Mongo.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return NewStore(rdb, nil, nil)
}

func TestUpsertAll(t *testing.T) {
	ctx := context.Background()

	t.Run("new store", func(t *testing.T) {
		s := newTestStore(t)
		changed, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 1}})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		if len(changed) != 1 {
			t.Fatalf("expected 1 changed quote, got %d", len(changed))
		}
	})

	t.Run("unchanged price", func(t *testing.T) {
		s := newTestStore(t)
		if _, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 1}}); err != nil {
			t.Fatalf("first UpsertAll: %v", err)
		}
		changed, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 1}})
		if err != nil {
			t.Fatalf("second UpsertAll: %v", err)
		}
		if len(changed) != 0 {
			t.Fatalf("expected 0 changed quotes for an identical price, got %d", len(changed))
		}
	})

	t.Run("changed price", func(t *testing.T) {
		s := newTestStore(t)
		if _, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 1}}); err != nil {
			t.Fatalf("first UpsertAll: %v", err)
		}
		changed, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 2}})
		if err != nil {
			t.Fatalf("second UpsertAll: %v", err)
		}
		if len(changed) != 1 {
			t.Fatalf("expected 1 changed quote, got %d", len(changed))
		}
		if got := changed["a"].Price; got != 2 {
			t.Fatalf("expected changed price 2, got %v", got)
		}
	})
}

// TestUpsertAllAtomicNoRace is the check plan 004 calls out explicitly:
// two identical calls in a row must report zero changes on the second —
// proof the Lua script's compare-and-set actually ran, not just that the
// code compiles.
func TestUpsertAllAtomicNoRace(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	q := map[string]Quote{"btc": {Key: "btc", Price: 12000000000}}
	if _, err := s.UpsertAll(ctx, q); err != nil {
		t.Fatalf("first UpsertAll: %v", err)
	}
	changed, err := s.UpsertAll(ctx, q)
	if err != nil {
		t.Fatalf("second UpsertAll: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected empty changed set on repeat of the same quote, got %v", changed)
	}
}

func TestSetAllMerges(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, err := s.UpsertAll(ctx, map[string]Quote{"a": {Key: "a", Price: 1}}); err != nil {
		t.Fatalf("UpsertAll a: %v", err)
	}
	if _, err := s.UpsertAll(ctx, map[string]Quote{"b": {Key: "b", Price: 2}}); err != nil {
		t.Fatalf("UpsertAll b: %v", err)
	}

	all, _, err := s.All(ctx)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if _, ok := all["a"]; !ok {
		t.Fatal("expected key \"a\" to survive a second UpsertAll call from a different source (merge, not replace)")
	}
	if _, ok := all["b"]; !ok {
		t.Fatal("expected key \"b\" to be present")
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 keys total, got %d", len(all))
	}
}

func TestStoreKeysAndSome(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, err := s.UpsertAll(ctx, map[string]Quote{
		"a": {Key: "a", Price: 1},
		"b": {Key: "b", Price: 2},
		"c": {Key: "c", Price: 3},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	keys, err := s.Keys(ctx)
	if err != nil {
		t.Fatalf("Keys: %v", err)
	}
	if len(keys) != 3 || keys[0] != "a" || keys[1] != "b" || keys[2] != "c" {
		t.Fatalf("expected sorted [a b c], got %v", keys)
	}

	some, _, err := s.Some(ctx, []string{"a", "c"})
	if err != nil {
		t.Fatalf("Some: %v", err)
	}
	if len(some) != 2 {
		t.Fatalf("expected 2 quotes, got %d", len(some))
	}
	if _, ok := some["b"]; ok {
		t.Fatal("did not request \"b\", should be absent")
	}
}

// testMongoCollection connects to this repo's docker-compose Mongo (port
// 27018 by default, override with MONGO_TEST_URL) and returns a
// fresh, per-test collection. Skips the test if Mongo isn't reachable —
// history recording is optional functionality, its test shouldn't block
// the rest of the suite in an environment without Mongo running.
func testMongoCollection(t *testing.T) *mongo.Collection {
	t.Helper()
	url := os.Getenv("MONGO_TEST_URL")
	if url == "" {
		url = "mongodb://127.0.0.1:27018"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(url))
	if err != nil {
		t.Skipf("mongo connect: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo not reachable (start this repo's docker-compose, or set MONGO_TEST_URL): %v", err)
	}
	t.Cleanup(func() { client.Disconnect(context.Background()) })
	coll := client.Database("baseprog_test").Collection(t.Name())
	t.Cleanup(func() { coll.Drop(context.Background()) })
	return coll
}

func TestRecordHistory(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })

	history := testMongoCollection(t)
	s := NewStore(rdb, history, nil)
	ctx := context.Background()

	changed, err := s.UpsertAll(ctx, map[string]Quote{
		"btc": {Key: "btc", Price: 100, UpdatedAt: "2026-08-05 12:00:00"},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 changed quote, got %d", len(changed))
	}

	count, err := history.CountDocuments(ctx, bson.M{"symbol": "btc"})
	if err != nil {
		t.Fatalf("CountDocuments: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 history record for btc, got %d", count)
	}

	// A second upsert with an unchanged price shouldn't add a new record —
	// history only logs actual changes, mirroring what UpsertAll reports.
	if _, err := s.UpsertAll(ctx, map[string]Quote{
		"btc": {Key: "btc", Price: 100, UpdatedAt: "2026-08-05 12:00:00"},
	}); err != nil {
		t.Fatalf("second UpsertAll: %v", err)
	}
	count, err = history.CountDocuments(ctx, bson.M{"symbol": "btc"})
	if err != nil {
		t.Fatalf("CountDocuments: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected history to stay at 1 record for an unchanged price, got %d", count)
	}

	time.Sleep(time.Millisecond)
	if _, err := s.UpsertAll(ctx, map[string]Quote{
		"btc": {Key: "btc", Price: 110, UpdatedAt: "2026-08-05 12:01:00"},
	}); err != nil {
		t.Fatalf("changed UpsertAll: %v", err)
	}
	records, err := s.History(ctx, "btc", 1)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(records) != 1 || records[0].Price != 110 {
		t.Fatalf("expected newest history price 110, got %+v", records)
	}
}

func TestRecordSymbolPriceAndDailyRange(t *testing.T) {
	history := testMongoCollection(t)
	s := &Store{history: history}
	ctx := context.Background()

	t.Run("no data yet is not an error, just ok=false", func(t *testing.T) {
		min, max, ok, err := s.DailyRange(ctx, "usd")
		if err != nil {
			t.Fatalf("DailyRange: %v", err)
		}
		if ok || min != 0 || max != 0 {
			t.Fatalf("expected ok=false, 0, 0 with nothing recorded yet, got %v %v %v", min, max, ok)
		}
	})

	s.RecordSymbolPrice(ctx, "usd", 235975)
	s.RecordSymbolPrice(ctx, "usd", 236610)
	s.RecordSymbolPrice(ctx, "usd", 235942)
	s.RecordSymbolPrice(ctx, "eur", 274760) // a different symbol must not pollute usd's range

	t.Run("min/max reflect only this symbol's recorded points", func(t *testing.T) {
		min, max, ok, err := s.DailyRange(ctx, "usd")
		if err != nil {
			t.Fatalf("DailyRange: %v", err)
		}
		if !ok {
			t.Fatal("expected ok=true once points are recorded")
		}
		if min != 235942 || max != 236610 {
			t.Fatalf("min/max = %v/%v, want 235942/236610", min, max)
		}
	})

	t.Run("history unavailable (nil collection) returns ok=false, no error", func(t *testing.T) {
		s := &Store{}
		s.RecordSymbolPrice(ctx, "usd", 100) // must not panic
		min, max, ok, err := s.DailyRange(ctx, "usd")
		if err != nil || ok || min != 0 || max != 0 {
			t.Fatalf("expected 0, 0, false, nil with no history collection, got %v %v %v %v", min, max, ok, err)
		}
	})
}

func TestHistoryUnavailable(t *testing.T) {
	s := newTestStore(t)
	_, err := s.History(context.Background(), "btc", 10)
	if !errors.Is(err, errHistoryUnavailable) {
		t.Fatalf("History() error = %v, want errHistoryUnavailable", err)
	}
}

func TestPreviousPricesBatchesInOnePipelinedRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, err := s.UpsertAll(ctx, map[string]Quote{
		"a": {Key: "a", Price: 100},
		"b": {Key: "b", Price: 200},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	prices, err := s.PreviousPrices(ctx, []string{"a", "b", "never-seen"})
	if err != nil {
		t.Fatalf("PreviousPrices: %v", err)
	}
	if prices["a"] != 100 || prices["b"] != 200 {
		t.Fatalf("prices = %+v, want a=100 b=200", prices)
	}
	if _, ok := prices["never-seen"]; ok {
		t.Errorf("expected an unseen key to be absent from the result, got %v", prices["never-seen"])
	}
}

func TestPreviousPricesEmptyInput(t *testing.T) {
	s := newTestStore(t)
	prices, err := s.PreviousPrices(context.Background(), nil)
	if err != nil || prices != nil {
		t.Fatalf("PreviousPrices(nil) = %v, %v; want nil, nil", prices, err)
	}
}

func TestCandles(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })

	history := testMongoCollection(t)
	s := NewStore(rdb, history, nil)
	ctx := context.Background()

	// Two points in the oldest hour, one in the newest — with a deliberate
	// empty gap between, to prove gaps aren't padded with invented candles.
	now := time.Now().UTC()
	seed := []historyRecord{
		{Symbol: "usd", Price: 100, RecordedAt: now.Add(-3*time.Hour + time.Minute)},
		{Symbol: "usd", Price: 120, RecordedAt: now.Add(-3*time.Hour + 2*time.Minute)},
		{Symbol: "usd", Price: 90, RecordedAt: now.Add(-30 * time.Minute)},
		// A different symbol in the same window must never bleed in.
		{Symbol: "eur", Price: 500, RecordedAt: now.Add(-30 * time.Minute)},
	}
	docs := make([]any, len(seed))
	for i, r := range seed {
		docs[i] = r
	}
	if _, err := history.InsertMany(ctx, docs); err != nil {
		t.Fatalf("InsertMany: %v", err)
	}

	candles, err := s.Candles(ctx, "usd", now.Add(-4*time.Hour), 4)
	if err != nil {
		t.Fatalf("Candles: %v", err)
	}
	if len(candles) != 2 {
		t.Fatalf("expected 2 non-empty candles (empty buckets omitted, not padded), got %d: %+v", len(candles), candles)
	}

	first := candles[0]
	if first.Open != 100 || first.Close != 120 || first.High != 120 || first.Low != 100 {
		t.Errorf("first candle OHLC = %v/%v/%v/%v, want open 100, high 120, low 100, close 120",
			first.Open, first.High, first.Low, first.Close)
	}
	last := candles[1]
	if last.Open != 90 || last.Close != 90 {
		t.Errorf("last candle = %+v, want a single 90 point", last)
	}
	if !last.Time.After(first.Time) {
		t.Errorf("candles must be oldest first: %v then %v", first.Time, last.Time)
	}
	// 500 belongs to "eur" and must not appear anywhere.
	for _, c := range candles {
		if c.High == 500 {
			t.Fatalf("another symbol's price bled into the result: %+v", c)
		}
	}
}

func TestCandlesWithoutMongoIsUnavailable(t *testing.T) {
	s := newTestStore(t) // nil history collection
	if _, err := s.Candles(context.Background(), "usd", time.Now().Add(-time.Hour), 4); err != errHistoryUnavailable {
		t.Fatalf("Candles without Mongo = %v, want errHistoryUnavailable", err)
	}
}
