package currency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"sync/atomic"
	"time"

	"baseprog/internal/platform/diskcap"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Store is the Redis-backed snapshot the endpoints read from. Requests
// never hit a source (tgju, Wallex, Tabdeal, ...) directly — each source's
// agent keeps this fresh.
//
// Three independent agents write into one Store concurrently (tgju's bulk
// snapshot every FETCH_INTERVAL, Wallex/Tabdeal's single-quote writes per
// WebSocket message). A naive "GET old, compare in Go, SET new" round trip
// has a race window between the GET and the SET across those writers, so
// UpsertAll runs the whole compare-and-set as a single Redis Lua script —
// atomic on Redis's side, not just locked in this process.
//
// Every quote lives in a Redis hash, resolved by redisLocation:
//
//   - Raw keys that are one of a canonical Symbol's sources (see
//     symbol_index.go, built from the live catalog — symbolstore.go)
//     share ONE hash per Symbol — "currency:{category}:{symbol}" — with
//     one price/json field
//     pair per source ("tgju_price"/"tgju_json", "wallex_price"/
//     "wallex_json", ...). bitcoin's tgju, Wallex, and Tabdeal quotes end
//     up as three field-pairs on "currency:crypto:bitcoin", not three
//     separate top-level keys — `HGETALL currency:crypto:bitcoin` shows
//     everything this platform knows about Bitcoin in one place.
//   - Every other raw key (the ~600 tgju keys with no canonical Symbol —
//     world forex cross-rates, IME funds/futures/options, ...) keeps one
//     hash per key: "currency:{category}:{key}", fields "price"/"json".
//
// Either way it's a hash with a plain-string "price" field (cheap to
// compare inside the Lua script with no JSON decoding needed) and a
// "json" field (the full encoded quote, for reads). This used to be two
// separate top-level keys per quote ("currency:{key}" and
// "currency:{key}:price") — halved to one hash per quote because with
// ~800 real quotes, 1600+ top-level keys made `SCAN`/`KEYS currency:*`
// genuinely hard to read. The {category} segment (see category.go's
// categoryForKey) groups that further — a flat "currency:*" SCAN over
// ~800 quotes is one undifferentiated wall of keys, "currency:gold:*",
// "currency:fx:*", "currency:crypto:*", ... makes browsing/inspecting the
// store in redis-cli actually usable. None of this is visible to
// callers: every public API (Get/Some/All/Keys, the item/latest/keys
// endpoints) still addresses quotes by their bare raw name — the
// category and symbol-grouping are purely where the hash physically
// lives.
type Store struct {
	rdb     *redis.Client
	history *mongo.Collection // nil disables history recording

	// indexes are built from the live catalog (symbolstore.go, Redis-
	// backed) — the runtime replacement for what used to be package-level
	// vars computed from a compiled-in symbolCatalog. A nil/empty record
	// list degrades cleanly: redisLocation just falls back to one hash
	// per raw key for everything, same as any key with no canonical
	// symbol always had. Atomic, not a plain field: symbol_crud.go's
	// write handlers can change the catalog live, from a NATS request, on
	// a goroutine that isn't the one calling redisLocation from an
	// in-flight UpsertAll — a swap must never be observed half-applied.
	indexes atomic.Pointer[storeIndexes]
}

type storeIndexes struct {
	keyIndex      map[string]keySource
	categoryIndex map[string]string
}

func NewStore(rdb *redis.Client, history *mongo.Collection, records []SymbolRecord) *Store {
	s := &Store{rdb: rdb, history: history}
	s.updateIndexes(records)
	return s
}

// updateIndexes rebuilds both indexes from the full current record list
// and atomically swaps them in — called once at construction and again,
// with the full refreshed list, whenever the catalog changes (see
// symbol_crud.go's refreshCatalog, catalog_refresh_agent.go).
func (s *Store) updateIndexes(records []SymbolRecord) {
	s.indexes.Store(&storeIndexes{
		keyIndex:      buildKeySourceIndex(records),
		categoryIndex: buildSymbolCategoryIndex(records),
	})
}

// historyRecord is one point-in-time snapshot of a quote, for
// price-history queries (e.g. "show me BTC's price over the last day") —
// something the Redis store's latest-only design can't answer.
type historyRecord struct {
	Symbol     string    `json:"key" bson:"symbol"`
	Price      float64   `json:"price" bson:"price"`
	High       float64   `json:"high,omitempty" bson:"high"`
	Low        float64   `json:"low,omitempty" bson:"low"`
	ChangePct  float64   `json:"change_pct,omitempty" bson:"change_pct"`
	Direction  string    `json:"direction,omitempty" bson:"direction"`
	UpdatedAt  string    `json:"updated_at,omitempty" bson:"updated_at"`
	RecordedAt time.Time `json:"recorded_at" bson:"recorded_at"`

	// Kind says which sort of point this is (historyKindRaw / historyKindSymbol);
	// absent on documents written before retention existed — see
	// classifyKind. Granularity is empty for an original tick and "1h" / "1d"
	// for a downsampled point, which then also carries Open/Close/Count (High
	// and Low are the bucket's extremes and Price is the close). See
	// history_rollup.go.
	Kind        string  `json:"kind,omitempty" bson:"kind,omitempty"`
	Granularity string  `json:"granularity,omitempty" bson:"granularity,omitempty"`
	Open        float64 `json:"open,omitempty" bson:"open,omitempty"`
	Close       float64 `json:"close,omitempty" bson:"close,omitempty"`
	Count       int64   `json:"count,omitempty" bson:"count,omitempty"`

	// ExpiresAt bounds the collection (LAW-BASEPROG-CURRENCY-30): a TTL
	// index deletes the document at this instant, 400 days after its
	// bucket start. Absent on legacy documents, which MongoDB's TTL
	// therefore never touches — those leave only through the rollup.
	ExpiresAt time.Time `json:"-" bson:"expires_at,omitempty"`
}

var errHistoryUnavailable = errors.New("price history is unavailable")

const keysSetKey = "currency:keys"

// keysZSetKey is the lexicographically ordered index over the same
// names (score 0 for all): paged reads (latest/keys) take one
// ZRANGE page and ZCARD for total instead of scanning every key
// (checkpoint 92 B-2). Maintained by the same upsert script that
// maintains keysSetKey; a legacy set without the index is backfilled
// once, atomically, on first paged read.
const keysZSetKey = "currency:keys:z"

// redisLocation resolves a raw store key to where it physically lives:
// the hash key, and the price/json field names within that hash. See the
// Store doc comment above for why this isn't always one hash per key.
func (s *Store) redisLocation(name string) (key, priceField, jsonField string) {
	idx := s.indexes.Load()
	if ks, ok := idx.keyIndex[name]; ok {
		return "currency:" + idx.categoryIndex[ks.Symbol] + ":" + ks.Symbol, ks.Source + "_price", ks.Source + "_json"
	}
	return "currency:" + categoryForKey(name) + ":" + name, "price", "json"
}

// seenField is the hash field holding when this quote was last received
// (Unix seconds) — the real-age signal of LAW-BASEPROG-CURRENCY-31. It
// sits beside the price/json pair under the same per-source prefix.
func seenField(priceField string) string {
	if priceField == "price" {
		return "seen"
	}
	return priceField[:len(priceField)-len("_price")] + "_seen"
}

// quoteHashTTL bounds how long a dead quote lingers in Redis
// (LAW-BASEPROG-CURRENCY-30): refreshed on every delivery, so only a
// source silent for 30 days loses its last quote — after which reads
// report not-found instead of serving a month-old price forever.
const quoteHashTTL = 30 * 24 * time.Hour

// upsertScript atomically, for each (key, price, json, name, priceField,
// jsonField, seenField, seen, preserve, ttl) tuple in the batch (ttl in
// seconds, derived from quoteHashTTL in Go — never a second hardcoded
// copy in Lua that can drift from the Go constant): reads the hash's
// current price field, writes the new price/json fields only on a real
// change (an unchanged price with unchanged metadata refreshes just the
// seen marker; changed metadata at the same price still rewrites the
// blob), adds the bare name to the keys set on EVERY delivery (so a
// lost keys set heals on the next unchanged tick, not only on a price
// change), refreshes the hash TTL, and records the name as "changed" if
// the hash didn't have that price field yet or its value differs from
// what was stored. Returns the list of changed names. No cjson needed —
// comparison is a plain string compare on the price field, which is why
// price is stored separately from the full JSON blob rather than
// requiring a decode of it. The field names are parameters (not
// hardcoded "price"/"json") because symbol-grouped keys (see
// redisLocation) share one hash across multiple sources, each writing
// its own field pair.
const upsertScriptSrc = `
local keysSet = KEYS[#KEYS - 1]
local keysZSet = KEYS[#KEYS]
local n = #KEYS - 2
local changed = {}
for i = 0, n - 1 do
	local key        = KEYS[i + 1]
	local price      = ARGV[i*9 + 1]
	local blob       = ARGV[i*9 + 2]
	local name       = ARGV[i*9 + 3]
	local priceField = ARGV[i*9 + 4]
	local jsonField  = ARGV[i*9 + 5]
	local seenField  = ARGV[i*9 + 6]
	local seen       = ARGV[i*9 + 7]
	local preserve   = ARGV[i*9 + 8]
	local ttl        = ARGV[i*9 + 9]
	local oldSeen = redis.call('HGET', key, seenField)
	-- A preserving rewrite (carry-over, reassert, derived) must never
	-- regress a quote a fresher real delivery already landed here:
	-- apparent freshness must not overwrite real freshness either
	-- (LAW-BASEPROG-CURRENCY-32).
	if preserve == '1' and oldSeen ~= false and tonumber(oldSeen) > tonumber(seen) then
		-- skip: the stored quote is confirmed newer than this rewrite
	else
		local old = redis.call('HGET', key, priceField)
		local oldBlob = redis.call('HGET', key, jsonField)
		if old == false or old ~= price then
			redis.call('HSET', key, priceField, price, jsonField, blob, seenField, seen)
			table.insert(changed, name)
		elseif oldBlob ~= blob then
			redis.call('HSET', key, jsonField, blob, seenField, seen)
		else
			redis.call('HSET', key, seenField, seen)
		end
		redis.call('SADD', keysSet, name)
		redis.call('ZADD', keysZSet, 0, name)
		redis.call('EXPIRE', key, ttl)
	end
end
return changed
`

var upsertScript = redis.NewScript(upsertScriptSrc)

// finiteQuote is the store-boundary numeric guard: NaN/Inf in any
// numeric field (or a non-positive price) is never a legitimate quote,
// and one such quote must not poison its whole batch at JSON marshal
// time (B2-P1-07). It is dropped, the rest of the batch lands.
func finiteQuote(q Quote) bool {
	for _, v := range []float64{q.Price, q.High, q.Low, q.Change, q.ChangePct} {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return q.Price > 0
}

// UpsertAll atomically merges q into the store and returns only the
// entries that are new or whose price changed. It is the REAL-DELIVERY
// path: every quote in q was just confirmed by its source, so the seen
// marker advances to now (LAW-BASEPROG-CURRENCY-31/32). Internal
// rewrites that are not a source confirmation — carry-over, reassert,
// derived quotes — must use UpsertPreserving instead, or they would
// make stale data look fresh and bypass the money gate.
func (s *Store) UpsertAll(ctx context.Context, q map[string]Quote) (map[string]Quote, error) {
	return s.upsert(ctx, q, false)
}

// UpsertPreserving is UpsertAll for internal rewrites: each quote keeps
// the ReceivedAt confirmation it already carries (0 = unknown age,
// never upgraded to now), the hash TTL is the remainder of the 30-day
// bound counted from that confirmation, and a rewrite older than what
// is already stored is skipped rather than regressing it
// (LAW-BASEPROG-CURRENCY-32, apparent freshness).
func (s *Store) UpsertPreserving(ctx context.Context, q map[string]Quote) (map[string]Quote, error) {
	return s.upsert(ctx, q, true)
}

func (s *Store) upsert(ctx context.Context, q map[string]Quote, preserve bool) (map[string]Quote, error) {
	if len(q) == 0 {
		return nil, nil
	}
	now := time.Now().UTC()
	keys := make([]string, 0, len(q)+1)
	argv := make([]any, 0, len(q)*9)
	kept := make(map[string]Quote, len(q))
	dropped := 0
	for name, quote := range q {
		if !finiteQuote(quote) {
			dropped++
			continue
		}
		seen := now.Unix()
		ttl := quoteHashTTL
		preserveArg := "0"
		if preserve {
			preserveArg = "1"
			seen = quote.ReceivedAt
			if seen < 0 {
				seen = 0 // unknown age stays unknown, never fresh
			}
			if seen > 0 {
				age := now.Unix() - seen
				if age >= int64(quoteHashTTL/time.Second) {
					dropped++ // beyond the storage bound: do not resurrect
					continue
				}
				if age > 0 {
					ttl = quoteHashTTL - time.Duration(age)*time.Second
				}
			}
		}
		quote.ReceivedAt = seen
		kept[name] = quote
		// The stored blob carries no received_at: the seen marker is
		// that signal, and keeping it out of the blob is what lets the
		// Lua script tell a truly unchanged quote from a metadata
		// change at the same price.
		stored := quote
		stored.ReceivedAt = 0
		blob, err := json.Marshal(stored)
		if err != nil {
			return nil, fmt.Errorf("currency store: marshal %q: %w", name, err)
		}
		key, priceField, jsonField := s.redisLocation(name)
		keys = append(keys, key)
		argv = append(argv, strconv.FormatFloat(quote.Price, 'f', -1, 64), string(blob), name, priceField, jsonField, seenField(priceField), strconv.FormatInt(seen, 10), preserveArg, int64(ttl/time.Second))
	}
	if dropped > 0 {
		log.Printf("currency store: dropped %d non-finite/non-positive/expired quote(s) from a batch of %d", dropped, len(q))
	}
	if len(kept) == 0 {
		return nil, nil
	}
	keys = append(keys, keysSetKey, keysZSetKey)

	res, err := upsertScript.Run(ctx, s.rdb, keys, argv...).Result()
	if err != nil {
		return nil, fmt.Errorf("currency store: upsert: %w", err)
	}
	names, ok := res.([]any)
	if !ok {
		return nil, fmt.Errorf("currency store: unexpected script result type %T", res)
	}
	changed := make(map[string]Quote, len(names))
	for _, n := range names {
		name, _ := n.(string)
		changed[name] = kept[name]
	}
	if !preserve {
		// Best-effort freshness marker, bounded by the same TTL as the
		// quotes themselves. A preserving rewrite is not a fetch and
		// must not move it (apparent freshness).
		s.rdb.Set(ctx, "currency:fetched_at", now.Format(time.RFC3339), quoteHashTTL)
	}

	s.recordHistory(ctx, changed)
	return changed, nil
}

// minuteHistoryModel is the single history write for one changed price
// (LAW-BASEPROG-CURRENCY-30): an upsert into that minute's candle
// document, so a key changing every second still stores at most 1440
// documents a day instead of one per tick. Open is set only on insert
// (the minute's first change), close/price track the latest, high/low
// are the minute's extremes and count is how many real changes folded
// in — OHLC stays exact, only sub-minute resolution is given up.
func minuteHistoryModel(kind, name string, price, high, low float64, updatedAt string, now time.Time) mongo.WriteModel {
	bucket := now.UTC().Truncate(time.Minute)
	hi, lo := price, price
	if high > hi {
		hi = high
	}
	if low > 0 && low < lo {
		lo = low
	}
	return mongo.NewUpdateOneModel().
		SetFilter(bson.M{"_id": rollupID(historyGranMinute, bucket, kind, name)}).
		SetUpdate(bson.M{
			"$setOnInsert": bson.M{
				"symbol": name, "kind": kind, "granularity": historyGranMinute,
				"open": price, "recorded_at": bucket,
				"expires_at": bucket.Add(historyMaxRetention),
			},
			"$set": bson.M{"price": price, "close": price, "updated_at": updatedAt},
			"$max": bson.M{"high": hi},
			"$min": bson.M{"low": lo},
			"$inc": bson.M{"count": int64(1)},
		}).
		SetUpsert(true)
}

// recordHistory folds each changed quote into its minute candle.
// Best-effort: nil history or a write error is logged, never returned
// as an error — history must never be able to break the Redis-backed
// read/write path the API actually depends on.
func (s *Store) recordHistory(ctx context.Context, changed map[string]Quote) {
	if s.history == nil || len(changed) == 0 {
		return
	}
	// LAW-BASEPROG-DISK-01: history writes fail closed at the cap;
	// the Redis quote path itself is unaffected.
	if err := diskcap.CheckMongoCached(ctx, s.history.Database(), int64(len(changed))*512); err != nil {
		log.Printf("currency store: history write rejected: %v", err)
		return
	}
	models := make([]mongo.WriteModel, 0, len(changed))
	now := time.Now().UTC()
	for name, q := range changed {
		models = append(models, minuteHistoryModel(historyKindRaw, name, q.Price, q.High, q.Low, q.UpdatedAt, now))
	}
	// Bounded batches (B2-P2-06): never one unbounded BulkWrite.
	for start := 0; start < len(models); start += 500 {
		end := start + 500
		if end > len(models) {
			end = len(models)
		}
		if _, err := s.history.BulkWrite(ctx, models[start:end], options.BulkWrite().SetOrdered(false)); err != nil {
			log.Printf("currency store: history write: %v", err)
			break
		}
	}
}

// History returns the newest recorded price changes for one raw quote key.
// The collection is optional, so callers get a clear error when MongoDB was
// unavailable at startup instead of a misleading empty history.
func (s *Store) History(ctx context.Context, key string, limit int) ([]historyRecord, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second) // query time cap (B2-P2-06)
	defer cancel()
	if s.history == nil {
		return nil, errHistoryUnavailable
	}
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	opts := options.Find().SetSort(bson.D{{Key: "recorded_at", Value: -1}}).SetLimit(int64(limit))
	// A downsampled point (see history_rollup.go) comes back as one record
	// whose High/Low/Open/Close/Count describe the whole bucket. Canonical
	// symbol prices that share the name are not raw ticks.
	cur, err := s.history.Find(ctx, bson.M{"symbol": key, "kind": bson.M{"$ne": historyKindSymbol}, "recorded_at": bson.M{"$lte": time.Now().UTC()}}, opts)
	if err != nil {
		return nil, fmt.Errorf("currency store: history %q: %w", key, err)
	}
	defer cur.Close(ctx)
	out := make([]historyRecord, 0)
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("currency store: decode history %q: %w", key, err)
	}
	return out, nil
}

// RecordSymbolPrice appends one canonical-symbol-level price point to
// the same history collection raw per-source ticks already use — same
// {symbol, recorded_at} index, just Symbol holds a canonical id (e.g.
// "usd") instead of a raw provider key. This is what DailyRange reads
// back: a symbol's already-blended, multi-source aggregate price isn't
// represented by any single raw key's own history, so symbolChangeAgent
// records its own computed result here on every genuine change.
// Best-effort, same as recordHistory — nil history or an insert error
// is logged, never returned as an error.
func (s *Store) RecordSymbolPrice(ctx context.Context, symbol string, price float64) {
	if s.history == nil {
		return
	}
	if err := diskcap.CheckMongoCached(ctx, s.history.Database(), 512); err != nil {
		log.Printf("currency store: symbol history write rejected: %v", err)
		return
	}
	if _, err := s.history.BulkWrite(ctx, []mongo.WriteModel{minuteHistoryModel(historyKindSymbol, symbol, price, 0, 0, "", time.Now().UTC())}, options.BulkWrite().SetOrdered(false)); err != nil {
		log.Printf("currency store: symbol price history insert: %v", err)
	}
}

// DailyRange returns symbol's lowest and highest recorded price over the
// last 24 hours, from the same history RecordSymbolPrice writes to — ok
// is false (never guessed as 0) when history is unavailable or nothing
// was recorded for this symbol in that window yet.
func (s *Store) DailyRange(ctx context.Context, symbol string) (min, max float64, ok bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second) // query time cap (B2-P2-06)
	defer cancel()
	if s.history == nil {
		return 0, 0, false, nil
	}
	since := time.Now().UTC().Add(-24 * time.Hour)
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"symbol": symbol, "kind": bson.M{"$ne": historyKindRaw}, "recorded_at": bson.M{"$gte": since, "$lte": time.Now().UTC()}}}},
		// Canonical points stay at full resolution for 7 days, so 24h never
		// reaches a rollup today; reading through the extremes keeps this
		// right if that window is ever shortened.
		{{Key: "$group", Value: bson.M{"_id": nil, "min": bson.M{"$min": readLowExpr}, "max": bson.M{"$max": readHighExpr}}}},
	}
	cur, err := s.history.Aggregate(ctx, pipeline, options.Aggregate())
	if err != nil {
		return 0, 0, false, fmt.Errorf("currency store: daily range %q: %w", symbol, err)
	}
	defer cur.Close(ctx)
	if !cur.Next(ctx) {
		return 0, 0, false, nil // nothing recorded for this symbol in the last 24h
	}
	var result struct {
		Min float64 `bson:"min"`
		Max float64 `bson:"max"`
	}
	if err := cur.Decode(&result); err != nil {
		return 0, 0, false, fmt.Errorf("currency store: decode daily range %q: %w", symbol, err)
	}
	return result.Min, result.Max, true, nil
}

// Candle is one OHLC bucket of a symbol's recorded prices. Time is the
// bucket's start (inclusive); a bucket with no recorded price in it is
// simply absent from the result rather than emitted as a flat or
// carried-forward candle, so a gap stays visibly a gap instead of being
// invented — the same "never guess a value" rule the rest of this
// service follows.
type Candle struct {
	Time  time.Time `json:"time"`
	Open  float64   `json:"open"`
	High  float64   `json:"high"`
	Low   float64   `json:"low"`
	Close float64   `json:"close"`
}

// Candles aggregates symbol's recorded price points from since until now
// into exactly buckets equal-width OHLC candles, computed by MongoDB
// itself ($group over a bucket index) rather than by pulling every raw
// point into this process and folding it here — a 7-day window can hold
// far more points than the handful of candles a caller wants back.
//
// Open/Close are the first/last point inside each bucket by recorded_at
// (hence the $sort before the $group, which is what makes $first/$last
// meaningful), High/Low its extremes.
//
// Points older than the full-resolution window may have been downsampled
// (history_rollup.go). A rolled point is read through its own open/high/
// low/close rather than a single price, and lands in the candle that holds
// its bucket start, so a candle narrower than the rolled bucket (an hour
// or a day) is coarser than the width asked for. Inside the untouched
// 7-day window nothing changes: the expressions reduce to the price.
func (s *Store) Candles(ctx context.Context, symbol string, since time.Time, buckets int) ([]Candle, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second) // query time cap (B2-P2-06)
	defer cancel()
	if s.history == nil {
		return nil, errHistoryUnavailable
	}
	if buckets <= 0 {
		return nil, fmt.Errorf("currency store: candles %q: buckets must be positive", symbol)
	}
	now := time.Now().UTC()
	if !since.Before(now) {
		return []Candle{}, nil
	}
	width := now.Sub(since) / time.Duration(buckets)
	if width <= 0 {
		return nil, fmt.Errorf("currency store: candles %q: window too short for %d buckets", symbol, buckets)
	}
	widthMillis := float64(width / time.Millisecond)

	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"symbol": symbol, "kind": bson.M{"$ne": historyKindRaw}, "recorded_at": bson.M{"$gte": since, "$lte": now}}}},
		{{Key: "$sort", Value: bson.D{{Key: "recorded_at", Value: 1}}}},
		{{Key: "$group", Value: bson.M{
			"_id": bson.M{"$floor": bson.M{"$divide": bson.A{
				bson.M{"$subtract": bson.A{"$recorded_at", since}},
				widthMillis,
			}}},
			"open":  bson.M{"$first": readOpenExpr},
			"close": bson.M{"$last": "$price"},
			"high":  bson.M{"$max": readHighExpr},
			"low":   bson.M{"$min": readLowExpr},
		}}},
		{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
	}
	cur, err := s.history.Aggregate(ctx, pipeline, options.Aggregate())
	if err != nil {
		return nil, fmt.Errorf("currency store: candles %q: %w", symbol, err)
	}
	defer cur.Close(ctx)

	out := make([]Candle, 0, buckets)
	for cur.Next(ctx) {
		var row struct {
			Bucket float64 `bson:"_id"`
			Open   float64 `bson:"open"`
			Close  float64 `bson:"close"`
			High   float64 `bson:"high"`
			Low    float64 `bson:"low"`
		}
		if err := cur.Decode(&row); err != nil {
			return nil, fmt.Errorf("currency store: decode candle %q: %w", symbol, err)
		}
		out = append(out, Candle{
			Time:  since.Add(time.Duration(row.Bucket) * width),
			Open:  row.Open,
			High:  row.High,
			Low:   row.Low,
			Close: row.Close,
		})
	}
	return out, cur.Err()
}

func (s *Store) Get(ctx context.Context, key string) (Quote, bool, error) {
	redisKey, priceField, jsonField := s.redisLocation(key)
	vals, err := s.rdb.HMGet(ctx, redisKey, jsonField, seenField(priceField)).Result()
	if err != nil {
		return Quote{}, false, fmt.Errorf("currency store: get %q: %w", key, err)
	}
	blob, _ := vals[0].(string)
	if blob == "" {
		return Quote{}, false, nil
	}
	var q Quote
	if err := json.Unmarshal([]byte(blob), &q); err != nil {
		return Quote{}, false, fmt.Errorf("currency store: decode %q: %w", key, err)
	}
	// The seen marker is fresher than the blob's own received_at (an
	// unchanged price refreshes only the marker), so it wins.
	if seen, _ := vals[1].(string); seen != "" {
		if unix, err := strconv.ParseInt(seen, 10, 64); err == nil {
			q.ReceivedAt = unix
		}
	}
	return q, true, nil
}

// PreviousPrices batches an HGET-per-key read of just the raw "price"
// string field (not the full JSON blob) for every key in keys into one
// pipelined Redis round trip, instead of N sequential ones — used by
// quality.go's jump-detection, which used to call Get once per quote in
// a plain for-loop (up to ~970 sequential round trips per tgju fetch
// cycle, sharing snapshotAgent's fixed 30s budget with the HTTP fetch
// itself; under any Redis latency this risked exhausting that budget and
// dropping the whole cycle's UpsertAll). A key with no previous value is
// simply absent from the result, not an error — same as Get's ok=false.
func (s *Store) PreviousPrices(ctx context.Context, keys []string) (map[string]float64, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	pipe := s.rdb.Pipeline()
	cmds := make(map[string]*redis.StringCmd, len(keys))
	for _, key := range keys {
		redisKey, priceField, _ := s.redisLocation(key)
		cmds[key] = pipe.HGet(ctx, redisKey, priceField)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("currency store: previous prices: %w", err)
	}
	out := make(map[string]float64, len(cmds))
	for key, cmd := range cmds {
		v, err := cmd.Result()
		if err != nil { // redis.Nil (never seen before) or a per-command error — just skip it
			continue
		}
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			out[key] = f
		}
	}
	return out, nil
}

func (s *Store) Some(ctx context.Context, names []string) (map[string]Quote, time.Time, error) {
	out := make(map[string]Quote, len(names))
	for _, name := range names {
		q, ok, err := s.Get(ctx, name)
		if err != nil {
			// One corrupt blob drops only its own key, never the
			// whole symbol/read (B2-P1-11).
			log.Printf("currency store: skipping corrupt quote %q: %v", name, err)
			continue
		}
		if ok {
			out[name] = q
		}
	}
	fetchedAt, err := s.fetchedAt(ctx)
	return out, fetchedAt, err
}

func (s *Store) All(ctx context.Context) (map[string]Quote, time.Time, error) {
	names, err := s.Keys(ctx)
	if err != nil {
		return nil, time.Time{}, err
	}
	out, fetchedAt, err := s.Some(ctx, names)
	return out, fetchedAt, err
}

// Keys lists the raw keys with a live quote, pruning set members whose
// hash field has expired (the set itself has no TTL, the hashes do —
// without pruning it would grow forever and report dead keys,
// B2-P1-11). Existence is one pipelined round trip for the whole set.
func (s *Store) Keys(ctx context.Context) ([]string, error) {
	names, err := s.rdb.SMembers(ctx, keysSetKey).Result()
	if err != nil {
		return nil, fmt.Errorf("currency store: keys: %w", err)
	}
	if len(names) == 0 {
		return names, nil
	}
	pipe := s.rdb.Pipeline()
	cmds := make([]*redis.BoolCmd, len(names))
	for i, name := range names {
		redisKey, _, jsonField := s.redisLocation(name)
		cmds[i] = pipe.HExists(ctx, redisKey, jsonField)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, fmt.Errorf("currency store: keys prune check: %w", err)
	}
	live := names[:0]
	var stale []any
	for i, name := range names {
		if ok, err := cmds[i].Result(); err == nil && ok {
			live = append(live, name)
		} else {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		s.rdb.SRem(ctx, keysSetKey, stale...)
		s.rdb.ZRem(ctx, keysZSetKey, stale...)
	}
	sort.Strings(live)
	return live, nil
}

// backfillKeysIndexScript builds the ordered index from a legacy
// keys set exactly once (only when the index is empty and the set is
// not): one atomic migration scan, never a per-request scan.
var backfillKeysIndexScript = redis.NewScript(`
if redis.call('ZCARD', KEYS[2]) == 0 and redis.call('SCARD', KEYS[1]) > 0 then
  for _, name in ipairs(redis.call('SMEMBERS', KEYS[1])) do
    redis.call('ZADD', KEYS[2], 0, name)
  end
end
return redis.call('ZCARD', KEYS[2])
`)

// KeysPage returns one lexicographic page of live quote keys with
// total and hasMore, reading only the page (plus refill past stale
// members pruned from both indexes) — never the whole keyspace
// (checkpoint 92 B-2). Total is ZCARD minus members pruned in this
// call; a stale member beyond the page still counts until a page
// reaches it, exactly as the set did before pruning.
func (s *Store) KeysPage(ctx context.Context, offset, limit int) (page []string, total int, hasMore bool, err error) {
	if limit <= 0 {
		limit = 1000
	}
	if offset < 0 {
		offset = 0
	}
	total64, err := backfillKeysIndexScript.Run(ctx, s.rdb, []string{keysSetKey, keysZSetKey}).Int64()
	if err != nil {
		return nil, 0, false, fmt.Errorf("currency store: keys page: %w", err)
	}
	total = int(total64)
	page = []string{}
	cursor := offset
	for len(page) < limit && cursor < total {
		want := limit - len(page)
		names, err := s.rdb.ZRange(ctx, keysZSetKey, int64(cursor), int64(cursor+want-1)).Result()
		if err != nil {
			return nil, 0, false, fmt.Errorf("currency store: keys page: %w", err)
		}
		if len(names) == 0 {
			break
		}
		cursor += len(names)
		pipe := s.rdb.Pipeline()
		cmds := make([]*redis.BoolCmd, len(names))
		for i, name := range names {
			redisKey, _, jsonField := s.redisLocation(name)
			cmds[i] = pipe.HExists(ctx, redisKey, jsonField)
		}
		if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
			return nil, 0, false, fmt.Errorf("currency store: keys page prune check: %w", err)
		}
		var stale []any
		for i, name := range names {
			if ok, err := cmds[i].Result(); err == nil && ok {
				page = append(page, name)
			} else {
				stale = append(stale, name)
			}
		}
		if len(stale) > 0 {
			s.rdb.SRem(ctx, keysSetKey, stale...)
			s.rdb.ZRem(ctx, keysZSetKey, stale...)
			total -= len(stale)
			cursor -= len(stale) // index shifted left under the cursor
		}
	}
	hasMore = offset+len(page) < total
	return page, total, hasMore, nil
}

func (s *Store) fetchedAt(ctx context.Context) (time.Time, error) {
	v, err := s.rdb.Get(ctx, "currency:fetched_at").Result()
	if err == redis.Nil {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("currency store: fetched_at: %w", err)
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, nil
	}
	return t, nil
}
