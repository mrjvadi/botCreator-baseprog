package currency

import (
	"context"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func ts(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}

// ---------------------------------------------------------------------------
// Pure logic.

func TestBucketStart(t *testing.T) {
	loc := time.FixedZone("x", 3*3600+1800)         // +03:30, not a UTC hour boundary
	in := time.Date(2026, 9, 12, 1, 15, 30, 0, loc) // = 2026-09-11 21:45:30 UTC
	if got, want := bucketStart(in, historyGranHour), ts("2026-09-11T21:00:00Z"); !got.Equal(want) {
		t.Errorf("hour bucket = %v, want %v", got, want)
	}
	if got, want := bucketStart(in, historyGranDay), ts("2026-09-11T00:00:00Z"); !got.Equal(want) {
		t.Errorf("day bucket = %v, want %v", got, want)
	}
	// Boundaries are inclusive at the start, exclusive at the end.
	if got := bucketStart(ts("2026-09-12T00:00:00Z"), historyGranDay); !got.Equal(ts("2026-09-12T00:00:00Z")) {
		t.Errorf("midnight belongs to the new day, got %v", got)
	}
	if got := bucketStart(ts("2026-09-11T23:59:59.999Z"), historyGranDay); !got.Equal(ts("2026-09-11T00:00:00Z")) {
		t.Errorf("23:59:59.999 belongs to the old day, got %v", got)
	}
	if got := bucketStart(ts("2026-09-11T22:00:00Z"), historyGranHour); !got.Equal(ts("2026-09-11T22:00:00Z")) {
		t.Errorf("22:00:00 starts its own hour, got %v", got)
	}
}

func TestTickOHLCZeroHighLow(t *testing.T) {
	at := ts("2026-09-01T10:00:00Z")
	z := tickOHLC(64.48, 0, 0, at)
	if z.Open != 64.48 || z.Close != 64.48 || z.High != 64.48 || z.Low != 64.48 || z.Count != 1 {
		t.Errorf("zero high/low must fall back to price, got %+v", z)
	}
	r := tickOHLC(64.48, 65, 63, at)
	if r.High != 65 || r.Low != 63 {
		t.Errorf("real high/low must be used, got %+v", r)
	}
	// Only the real one of the pair is used.
	m := tickOHLC(10, 12, 0, at)
	if m.High != 12 || m.Low != 10 {
		t.Errorf("mixed high/low = %+v", m)
	}
}

func TestMergeFoldsOHLC(t *testing.T) {
	t0 := ts("2026-09-01T10:00:00Z")
	ticks := []ohlc{
		tickOHLC(10, 0, 0, t0),
		tickOHLC(14, 15, 0, t0.Add(time.Minute)),
		tickOHLC(8, 0, 7, t0.Add(2*time.Minute)),
		tickOHLC(11, 0, 0, t0.Add(3*time.Minute)),
	}
	var all ohlc
	for _, k := range ticks {
		all = all.merge(k)
	}
	if all.Open != 10 || all.Close != 11 || all.High != 15 || all.Low != 7 || all.Count != 4 {
		t.Fatalf("fold = %+v", all)
	}
	if !all.OpenAt.Equal(t0) || !all.CloseAt.Equal(t0.Add(3*time.Minute)) {
		t.Errorf("open/close times = %v / %v", all.OpenAt, all.CloseAt)
	}

	// Merge is order independent on time, and two-level (hours -> day)
	// equals one-level (ticks -> day).
	a := ticks[0].merge(ticks[1])
	b := ticks[2].merge(ticks[3])
	if got := b.merge(a); got != all {
		t.Errorf("reversed merge = %+v, want %+v", got, all)
	}
	if got := a.merge(b); got != all {
		t.Errorf("hour->day merge = %+v, want %+v", got, all)
	}
	// Empty is the identity.
	if got := (ohlc{}).merge(all); got != all {
		t.Errorf("empty.merge = %+v", got)
	}
	if got := all.merge(ohlc{}); got != all {
		t.Errorf("merge(empty) = %+v", got)
	}
}

func TestClassifyKind(t *testing.T) {
	cases := []struct{ kind, updatedAt, want string }{
		{"raw", "", historyKindRaw},
		{"symbol", "2026-09-12 21:50:08", historyKindSymbol}, // explicit marker beats shape
		{"", "2026-09-12 21:50:08", historyKindRaw},          // legacy raw tick: provider timestamp
		{"", "", historyKindSymbol},                          // legacy canonical: RecordSymbolPrice has none
	}
	for _, c := range cases {
		if got := classifyKind(c.kind, c.updatedAt); got != c.want {
			t.Errorf("classifyKind(%q,%q) = %q, want %q", c.kind, c.updatedAt, got, c.want)
		}
	}
}

func TestTierForEdges(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")

	// Minute candles for the first historyMinuteRetention, then hourly,
	// then daily after historyHourlyRetention — same tiers for raw and
	// symbol since LAW-BASEPROG-CURRENCY-30.
	minuteCut := now.Add(-historyMinuteRetention).Truncate(time.Hour)
	dayCut := now.Add(-historyHourlyRetention).Truncate(24 * time.Hour)
	for _, kind := range historyKinds {
		tier := func(at time.Time) string { return tierFor(kind, at, now) }
		if got := tier(now); got != historyGranMinute {
			t.Errorf("%s recent = %q, want minute", kind, got)
		}
		if got := tier(minuteCut); got != historyGranMinute {
			t.Errorf("%s exactly at the minute cutoff is still minute, got %q", kind, got)
		}
		if got := tier(minuteCut.Add(-time.Second)); got != historyGranHour {
			t.Errorf("%s one second older is hourly, got %q", kind, got)
		}
		if got := tier(dayCut); got != historyGranHour {
			t.Errorf("%s exactly at the daily cutoff is still hourly, got %q", kind, got)
		}
		if got := tier(dayCut.Add(-time.Second)); got != historyGranDay {
			t.Errorf("%s one second older is daily, got %q", kind, got)
		}
	}

	// Cutoffs are whole buckets, so no partially-old bucket is ever rolled.
	c := rollupCutoffsFor(historyKindRaw, now)
	if c.hour != c.hour.Truncate(time.Hour) || c.day != c.day.Truncate(24*time.Hour) {
		t.Errorf("cutoffs not bucket aligned: %+v", c)
	}
	if historyMinuteRetention >= historyHourlyRetention || historyHourlyRetention >= historyMaxRetention {
		t.Errorf("tier thresholds out of order")
	}
}

func TestRollupIDs(t *testing.T) {
	a := rollupID(historyGranHour, ts("2026-09-01T10:00:00Z"), historyKindRaw, "x")
	if a != "1h|2026-09-01T10:00:00Z|raw|x" {
		t.Errorf("id = %q", a)
	}
	// Deterministic, distinct per kind and symbol.
	if a != rollupID(historyGranHour, ts("2026-09-01T10:30:00Z").Truncate(time.Hour), historyKindRaw, "x") {
		t.Errorf("same bucket must give the same id")
	}
	if a == rollupID(historyGranHour, ts("2026-09-01T10:00:00Z"), historyKindSymbol, "x") {
		t.Errorf("kind must be part of the id")
	}
	// Chronological order == lexicographic order, which the range scans rely on.
	ids := []string{
		rollupID(historyGranHour, ts("2026-09-02T00:00:00Z"), "raw", "a"),
		rollupID(historyGranHour, ts("2026-09-01T23:00:00Z"), "raw", "z"),
		rollupID(historyGranHour, ts("2026-09-01T09:00:00Z"), "raw", "m"),
	}
	sort.Strings(ids)
	if !strings.Contains(ids[0], "09-01T09") || !strings.Contains(ids[2], "09-02T00") {
		t.Errorf("ids do not sort chronologically: %v", ids)
	}
	lo, hi := historyGranHour+"|", historyGranHour+"}"
	for _, id := range ids {
		if id < lo || id >= hi {
			t.Errorf("%q outside the hourly id range", id)
		}
	}
	if d := rollupID(historyGranDay, ts("2026-09-01T00:00:00Z"), "raw", "a"); d >= lo && d < hi {
		t.Errorf("daily id %q leaks into the hourly range", d)
	}
}

// A rolled document must read, to a candle consumer, as its own OHLC - and a
// fold of rolled documents must equal the fold of the ticks they replaced.
func TestRolledRecordReadsAsOHLC(t *testing.T) {
	t0 := ts("2026-09-01T10:00:00Z")
	ticks := []historyRecord{
		{Symbol: "usd", Price: 100, RecordedAt: t0},
		{Symbol: "usd", Price: 130, RecordedAt: t0.Add(time.Minute)},
		{Symbol: "usd", Price: 90, RecordedAt: t0.Add(2 * time.Minute)},
		{Symbol: "usd", Price: 110, RecordedAt: t0.Add(3 * time.Minute)},
	}
	var fromTicks ohlc
	for _, k := range ticks {
		fromTicks = fromTicks.merge(k.asOHLC())
	}
	doc := newRollupDoc("usd", historyKindSymbol, historyGranHour, t0, fromTicks, "")
	rolled := historyRecord{
		Symbol: doc.Symbol, Price: doc.Price, High: doc.High, Low: doc.Low, RecordedAt: doc.RecordedAt,
		Kind: doc.Kind, Granularity: doc.Granularity, Open: doc.Open, Close: doc.Close, Count: doc.Count,
	}
	got := rolled.asOHLC()
	if got.Open != 100 || got.High != 130 || got.Low != 90 || got.Close != 110 || got.Count != 4 {
		t.Fatalf("rolled doc reads as %+v", got)
	}
	if doc.Price != doc.Close {
		t.Errorf("price must mirror close")
	}
	// A plain tick is unaffected.
	if tk := ticks[1].asOHLC(); tk.Open != 130 || tk.High != 130 || tk.Low != 130 || tk.Close != 130 {
		t.Errorf("tick reads as %+v", tk)
	}
}

// ---------------------------------------------------------------------------
// Mongo-backed (skipped without the local docker-compose Mongo, like the
// other history tests; uses a throwaway collection in baseprog_test).

type tick struct {
	symbol    string
	price     float64
	high, low float64
	updatedAt string
	kind      string // "" = legacy, unmarked
	at        time.Time
}

func insertTicks(t *testing.T, coll *mongo.Collection, ticks []tick) {
	t.Helper()
	docs := make([]any, len(ticks))
	for i, k := range ticks {
		d := bson.D{
			{Key: "_id", Value: bson.NewObjectIDFromTimestamp(k.at)},
			{Key: "symbol", Value: k.symbol},
			{Key: "price", Value: k.price},
			{Key: "high", Value: k.high},
			{Key: "low", Value: k.low},
			{Key: "change_pct", Value: 0.0},
			{Key: "direction", Value: ""},
			{Key: "updated_at", Value: k.updatedAt},
			{Key: "recorded_at", Value: k.at},
		}
		if k.kind != "" {
			d = append(d, bson.E{Key: "kind", Value: k.kind})
		}
		docs[i] = d
	}
	if _, err := coll.InsertMany(context.Background(), docs); err != nil {
		t.Fatalf("seeding: %v", err)
	}
}

func testRoller(t *testing.T, now time.Time) (*historyRoller, *mongo.Collection) {
	t.Helper()
	coll := testMongoCollection(t)
	r := newHistoryRoller(coll)
	r.now = func() time.Time { return now }
	return r, coll
}

func countWhere(t *testing.T, coll *mongo.Collection, f bson.M) int64 {
	t.Helper()
	n, err := coll.CountDocuments(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func findRollup(t *testing.T, coll *mongo.Collection, id string) historyRecord {
	t.Helper()
	var r historyRecord
	if err := coll.FindOne(context.Background(), bson.M{"_id": id}).Decode(&r); err != nil {
		t.Fatalf("rollup %q: %v", id, err)
	}
	return r
}

func TestRollupHourly(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()

	// Raw ticks 3 days old (past the raw full-resolution window, inside the hourly tier).
	h := ts("2026-09-27T10:00:00Z")
	hc := now.Add(-historyFullResSymbol / 2).Truncate(time.Hour)
	insertTicks(t, coll, []tick{
		{symbol: "biquote_xauusd", price: 100, updatedAt: "2026-09-27 10:00:01", at: h.Add(1 * time.Minute)},
		{symbol: "biquote_xauusd", price: 130, high: 135, low: 95, updatedAt: "x", kind: "raw", at: h.Add(2 * time.Minute)},
		{symbol: "biquote_xauusd", price: 110, updatedAt: "x", at: h.Add(59*time.Minute + 59*time.Second)},
		{symbol: "alanchand_xag", price: 64, updatedAt: "x", at: h.Add(5 * time.Minute)},
		// Next hour: must land in its own bucket.
		{symbol: "biquote_xauusd", price: 200, updatedAt: "x", at: h.Add(time.Hour)},
		// Canonical inside its full-resolution window: untouched.
		{symbol: "usd", price: 50, at: hc.Add(3 * time.Minute)},
		{symbol: "usd", price: 51, kind: "symbol", at: hc.Add(4 * time.Minute)},
		// Raw tick inside the raw full-resolution window: untouched.
		{symbol: "biquote_xauusd", price: 300, updatedAt: "x", at: now.Add(-time.Hour)},
	})

	// Dry run: reports, writes nothing.
	rep, err := r.Run(ctx, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	ts1 := rep.Tiers["raw/1h"]
	if ts1 == nil || ts1.Examined != 5 || ts1.RollupsWritten != 3 || ts1.Deleted != 5 || ts1.Buckets != 2 {
		t.Fatalf("dry-run raw/1h = %+v", ts1)
	}
	if rep.Tiers["symbol/1h"] != nil {
		t.Errorf("canonical points are inside their full-resolution window: %+v", rep.Tiers["symbol/1h"])
	}
	if n := countWhere(t, coll, bson.M{}); n != 8 {
		t.Fatalf("dry run changed the collection: %d docs", n)
	}

	// Real run.
	rep, err = r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	if s := rep.Tiers["raw/1h"]; s.Examined != 5 || s.Rolled != 5 || s.Deleted != 5 || s.RollupsWritten != 3 || s.AlreadyRolled != 0 {
		t.Fatalf("raw/1h = %+v", s)
	}
	if n := countWhere(t, coll, bson.M{}); n != 3+3 { // 3 rollups + 2 canonical + 1 recent raw
		t.Fatalf("collection has %d docs after the run", n)
	}

	x := findRollup(t, coll, rollupID(historyGranHour, h, historyKindRaw, "biquote_xauusd"))
	if x.Open != 100 || x.Close != 110 || x.High != 135 || x.Low != 95 || x.Count != 3 || x.Price != 110 ||
		x.Granularity != historyGranHour || x.Kind != historyKindRaw || !x.RecordedAt.Equal(h) {
		t.Fatalf("xauusd hour rollup = %+v", x)
	}
	nx := findRollup(t, coll, rollupID(historyGranHour, h.Add(time.Hour), historyKindRaw, "biquote_xauusd"))
	if nx.Open != 200 || nx.Count != 1 {
		t.Errorf("next hour = %+v", nx)
	}
	if n := countWhere(t, coll, bson.M{"symbol": "usd", "granularity": bson.M{"$exists": false}}); n != 2 {
		t.Errorf("canonical docs touched: %d left", n)
	}

	// Re-running folds nothing again.
	rep, err = r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, s := range rep.Tiers {
		if s.Examined != 0 {
			t.Errorf("second run examined docs in %s: %+v", k, s)
		}
	}
	if n := countWhere(t, coll, bson.M{}); n != 6 {
		t.Errorf("second run changed the collection: %d", n)
	}
}

// A crash between writing the rollups and deleting the originals must lose
// nothing and count nothing twice.
func TestRollupCrashBetweenWriteAndDelete(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()
	h := ts("2026-09-27T10:00:00Z")
	insertTicks(t, coll, []tick{
		{symbol: "k", price: 10, updatedAt: "x", at: h.Add(time.Minute)},
		{symbol: "k", price: 20, updatedAt: "x", at: h.Add(2 * time.Minute)},
		{symbol: "k", price: 30, updatedAt: "x", at: h.Add(3 * time.Minute)},
	})

	// Simulate the crash: the rollup exists exactly as the interrupted
	// run's first write left it — merged_srcs already names the tick
	// tier — and two of the three originals were already deleted. The
	// re-run must be a true no-op for the rollup (count stays 3) and
	// only delete the leftover original.
	id := rollupID(historyGranHour, h, historyKindRaw, "k")
	doc := newRollupDoc("k", historyKindRaw, historyGranHour, h, ohlc{Open: 10, High: 30, Low: 10, Close: 30, Count: 3, OpenAt: h.Add(time.Minute), CloseAt: h.Add(3 * time.Minute)}, "")
	if _, err := coll.InsertOne(ctx, doc); err != nil {
		t.Fatal(err)
	}
	if _, err := coll.DeleteMany(ctx, bson.M{"price": bson.M{"$in": bson.A{10.0, 20.0}}}); err != nil {
		t.Fatal(err)
	}

	rep, err := r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Tiers["raw/1h"]
	if s.RollupsWritten != 0 || s.RollupsExisting != 1 || s.Rolled != 0 || s.AlreadyRolled != 1 || s.Deleted != 1 {
		t.Fatalf("resume = %+v", s)
	}
	got := findRollup(t, coll, id)
	if got.Count != 3 || got.Open != 10 || got.Close != 30 || got.High != 30 || got.Low != 10 {
		t.Fatalf("rollup was altered or double counted: %+v", got)
	}
	if n := countWhere(t, coll, bson.M{}); n != 1 {
		t.Fatalf("expected only the rollup left, got %d docs", n)
	}
}

func insertMinuteCandle(t *testing.T, coll *mongo.Collection, symbol string, at time.Time, o ohlc) {
	t.Helper()
	doc := newRollupDoc(symbol, historyKindRaw, historyGranMinute, at, o, "")
	if _, err := coll.InsertOne(context.Background(), doc); err != nil {
		t.Fatal(err)
	}
}

// Transition hour: legacy ticks and minute candles of the same bucket
// both fold into the hourly rollup, each tier exactly once, and the
// marker records both tiers.
func TestRollupTransitionTiersMergeOnce(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()
	h := ts("2026-09-27T10:00:00Z")
	insertTicks(t, coll, []tick{
		{symbol: "k", price: 10, updatedAt: "x", at: h.Add(time.Minute)},
		{symbol: "k", price: 20, updatedAt: "x", at: h.Add(2 * time.Minute)},
	})
	insertMinuteCandle(t, coll, "k", h.Add(30*time.Minute),
		ohlc{Open: 15, High: 26, Low: 14, Close: 25, Count: 5, OpenAt: h.Add(30 * time.Minute), CloseAt: h.Add(30 * time.Minute)})

	rep, err := r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Tiers["raw/1h"]
	if s.Examined != 3 || s.Rolled != 3 || s.AlreadyRolled != 0 || s.RollupsWritten != 2 || s.RollupsExisting != 1 || s.Deleted != 3 {
		t.Fatalf("transition = %+v", s)
	}
	var got rollupDoc
	if err := coll.FindOne(ctx, bson.M{"_id": rollupID(historyGranHour, h, historyKindRaw, "k")}).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Count != 7 || got.Open != 10 || got.Close != 25 || got.High != 26 || got.Low != 10 {
		t.Fatalf("merged rollup = %+v, want count 7 (2 ticks + 5 minute)", got)
	}
	if len(got.MergedSrcs) != 2 || !hasMergedSrc(got.MergedSrcs, "") || !hasMergedSrc(got.MergedSrcs, historyGranMinute) {
		t.Fatalf("merged_srcs = %v, want tick and 1m", got.MergedSrcs)
	}
	if n := countWhere(t, coll, bson.M{}); n != 1 {
		t.Fatalf("expected only the hourly rollup left, got %d docs", n)
	}
}

// Crash after the minute tier merged into an existing hourly rollup but
// before the minute candles were deleted: the re-run is a no-op and
// count does not inflate.
func TestRollupMinuteCrashRerunIsNoOp(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()
	h := ts("2026-09-27T10:00:00Z")
	doc := newRollupDoc("k", historyKindRaw, historyGranHour, h,
		ohlc{Open: 10, High: 26, Low: 10, Close: 25, Count: 7, OpenAt: h.Add(time.Minute), CloseAt: h.Add(30 * time.Minute)}, "")
	doc.MergedSrcs = append(doc.MergedSrcs, historyGranMinute)
	if _, err := coll.InsertOne(ctx, doc); err != nil {
		t.Fatal(err)
	}
	insertMinuteCandle(t, coll, "k", h.Add(30*time.Minute),
		ohlc{Open: 15, High: 26, Low: 14, Close: 25, Count: 5, OpenAt: h.Add(30 * time.Minute), CloseAt: h.Add(30 * time.Minute)})

	rep, err := r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := rep.Tiers["raw/1h"]
	if s.RollupsWritten != 0 || s.RollupsExisting != 1 || s.Rolled != 0 || s.AlreadyRolled != 1 || s.Deleted != 1 {
		t.Fatalf("resume = %+v", s)
	}
	got := findRollup(t, coll, doc.ID)
	if got.Count != 7 {
		t.Fatalf("count inflated on crash re-run: %+v", got)
	}
	if n := countWhere(t, coll, bson.M{}); n != 1 {
		t.Fatalf("expected only the rollup left, got %d docs", n)
	}
}

func TestRollupKindClassification(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()

	// Both kinds are past their full-resolution window, inside the hourly tier.
	h := now.Add(-historyFullResSymbol).Truncate(time.Hour).Add(-2 * time.Hour)
	insertTicks(t, coll, []tick{
		{symbol: "gold18", price: 1, at: h.Add(1 * time.Minute)},                                   // legacy canonical (no updated_at)
		{symbol: "gold18", price: 2, at: h.Add(2 * time.Minute), updatedAt: "", kind: "symbol"},    // marked canonical
		{symbol: "tgju_x", price: 5, at: h.Add(3 * time.Minute), updatedAt: "2026-09-20 10:00:00"}, // legacy raw
		{symbol: "tgju_x", price: 6, at: h.Add(4 * time.Minute), updatedAt: "", kind: "raw"},       // marked raw, empty timestamp
		{symbol: "same", price: 7, at: h.Add(5 * time.Minute), updatedAt: "", kind: "symbol"},      // same name, different kinds
		{symbol: "same", price: 8, at: h.Add(6 * time.Minute), updatedAt: "yes", kind: "raw"},
	})
	if _, err := r.Run(ctx, false, 0); err != nil {
		t.Fatal(err)
	}
	g := findRollup(t, coll, rollupID(historyGranHour, h, historyKindSymbol, "gold18"))
	if g.Count != 2 || g.Open != 1 || g.Close != 2 {
		t.Errorf("gold18 = %+v", g)
	}
	x := findRollup(t, coll, rollupID(historyGranHour, h, historyKindRaw, "tgju_x"))
	if x.Count != 2 || x.Open != 5 || x.Close != 6 {
		t.Errorf("tgju_x = %+v", x)
	}
	a := findRollup(t, coll, rollupID(historyGranHour, h, historyKindSymbol, "same"))
	b := findRollup(t, coll, rollupID(historyGranHour, h, historyKindRaw, "same"))
	if a.Count != 1 || a.Close != 7 || b.Count != 1 || b.Close != 8 {
		t.Errorf("kinds collided: %+v %+v", a, b)
	}
	if n := countWhere(t, coll, bson.M{}); n != 4 {
		t.Errorf("%d docs left, want 4 rollups", n)
	}

	// The Mongo predicate and the Go classifier agree on every shape.
	for _, c := range []struct{ kind, updatedAt string }{{"", ""}, {"", "x"}, {"raw", ""}, {"raw", "x"}, {"symbol", ""}, {"symbol", "x"}} {
		for _, present := range []bool{true, false} {
			if !present && c.updatedAt != "" {
				continue
			}
			doc := bson.M{}
			if c.kind != "" {
				doc["kind"] = c.kind
			}
			if present {
				doc["updated_at"] = c.updatedAt
			}
			want := classifyKind(c.kind, c.updatedAt)
			coll2 := coll.Database().Collection(t.Name() + "_shape")
			t.Cleanup(func() { coll2.Drop(context.Background()) })
			_, _ = coll2.DeleteMany(ctx, bson.M{})
			if _, err := coll2.InsertOne(ctx, doc); err != nil {
				t.Fatal(err)
			}
			for _, k := range historyKinds {
				n, err := coll2.CountDocuments(ctx, kindClause(k))
				if err != nil {
					t.Fatal(err)
				}
				if (n == 1) != (k == want) {
					t.Errorf("doc %v: Mongo says kind %s match=%v, Go says %s", doc, k, n == 1, want)
				}
			}
		}
	}
}

func TestRollupDailyFromHourly(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()

	// 40 days old, well past the hourly retention: ticks across three hours of one day plus a
	// zero-high/low one. Plus a point still inside the hourly tier.
	d := ts("2026-08-21T00:00:00Z")
	hourlyOnly := now.Add(-historyFullResSymbol - 3*time.Hour)
	insertTicks(t, coll, []tick{
		{symbol: "usd", price: 100, at: d.Add(1*time.Hour + time.Minute)},
		{symbol: "usd", price: 140, at: d.Add(1*time.Hour + 2*time.Minute)},
		{symbol: "usd", price: 90, at: d.Add(5 * time.Hour)},
		{symbol: "usd", price: 120, at: d.Add(23*time.Hour + 59*time.Minute)},
		{symbol: "usd", price: 77, at: hourlyOnly}, // hourly tier only
	})
	rep, err := r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	hs, ds := rep.Tiers["symbol/1h"], rep.Tiers["symbol/1d"]
	if hs.RollupsWritten != 4 { // 3 hours on 08-21 + 1 hourly-only
		t.Fatalf("hourly = %+v", hs)
	}
	if ds == nil || ds.RollupsWritten != 1 || ds.Examined != 3 || ds.Deleted != 3 {
		t.Fatalf("daily = %+v", ds)
	}
	day := findRollup(t, coll, rollupID(historyGranDay, d, historyKindSymbol, "usd"))
	if day.Open != 100 || day.Close != 120 || day.High != 140 || day.Low != 90 || day.Count != 4 || day.Granularity != historyGranDay || !day.RecordedAt.Equal(d) {
		t.Fatalf("daily rollup = %+v", day)
	}
	if n := countWhere(t, coll, bson.M{"granularity": historyGranHour}); n != 1 {
		t.Errorf("hourly docs of the rolled day must be gone, %d hourly left (want the hourly-only one)", n)
	}
	// Idempotent.
	rep, err = r.Run(ctx, false, 0)
	if err != nil {
		t.Fatal(err)
	}
	for k, s := range rep.Tiers {
		if s.RollupsWritten != 0 || s.Deleted != 0 {
			t.Errorf("second run did work in %s: %+v", k, s)
		}
	}
	if n := countWhere(t, coll, bson.M{}); n != 2 {
		t.Errorf("%d docs, want daily + one hourly", n)
	}
}

func TestRollupDayCrashKeepsHourlies(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	ctx := context.Background()
	d := ts("2026-08-21T00:00:00Z")
	insertTicks(t, coll, []tick{
		{symbol: "usd", price: 100, at: d.Add(time.Hour)},
		{symbol: "usd", price: 120, at: d.Add(2 * time.Hour)},
	})
	// Daily is written but its hourlies were never deleted (crash).
	day := newRollupDoc("usd", historyKindSymbol, historyGranDay, d, ohlc{Open: 100, High: 120, Low: 100, Close: 120, Count: 2, OpenAt: d.Add(time.Hour), CloseAt: d.Add(2 * time.Hour)}, historyGranHour)
	if _, err := coll.InsertOne(ctx, day); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, false, 0); err != nil {
		t.Fatal(err)
	}
	got := findRollup(t, coll, day.ID)
	if got.Count != 2 {
		t.Errorf("daily double counted: %+v", got)
	}
	if n := countWhere(t, coll, bson.M{}); n != 1 {
		t.Errorf("%d docs left, want just the daily", n)
	}
}

func TestRollupMaxBuckets(t *testing.T) {
	now := ts("2026-09-30T12:34:56Z")
	r, coll := testRoller(t, now)
	h := ts("2026-09-20T10:00:00Z")
	insertTicks(t, coll, []tick{
		{symbol: "a", price: 1, at: h},
		{symbol: "a", price: 2, at: h.Add(time.Hour)},
		{symbol: "a", price: 3, at: h.Add(2 * time.Hour)},
	})
	rep, err := r.Run(context.Background(), false, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Truncated || rep.Tiers["symbol/1h"].Buckets != 2 {
		t.Fatalf("report = %+v / %+v", rep, rep.Tiers["symbol/1h"])
	}
	if n := countWhere(t, coll, bson.M{"granularity": bson.M{"$exists": false}}); n != 1 {
		t.Errorf("%d originals left, want 1", n)
	}
}

func TestRollupBusy(t *testing.T) {
	r := newHistoryRoller(nil)
	if _, err := r.begin(true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.begin(false); err != errRollupBusy {
		t.Fatalf("second begin = %v, want errRollupBusy", err)
	}
}

// Candles, History and DailyRange over a mix of rolled and original points.
func TestReadersSeeRolledPoints(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	coll := testMongoCollection(t)
	s := NewStore(newTestStore(t).rdb, coll, nil)
	r := newHistoryRoller(coll)
	ctx := context.Background()

	// Canonical ticks in the hourly tier (past the full-resolution window,
	// inside the hourly retention) + fresh ones.
	oldAge := historyHourlyRetention - 24*time.Hour
	old := now.Add(-oldAge).Truncate(time.Hour)
	insertTicks(t, coll, []tick{
		{symbol: "usd", price: 100, at: old.Add(1 * time.Minute)},
		{symbol: "usd", price: 150, at: old.Add(2 * time.Minute)},
		{symbol: "usd", price: 80, at: old.Add(3 * time.Minute)},
		{symbol: "usd", price: 120, at: old.Add(4 * time.Minute)},
		{symbol: "usd", price: 200, kind: "symbol", at: now.Add(-2 * time.Hour)},
		{symbol: "usd", price: 210, kind: "symbol", at: now.Add(-1 * time.Hour)},
		// Another symbol and a raw key sharing the name must not bleed in.
		{symbol: "eur", price: 999, at: old.Add(time.Minute)},
		{symbol: "usd", price: 5555, kind: "raw", updatedAt: "x", at: old.Add(time.Minute)},
	})

	// Two wide candles, so the rolled hour cannot straddle a boundary
	// however the test's clock falls.
	// Two candles: the rolled points fall in the first, the fresh ones in the second.
	candleSince := now.Add(-2 * (oldAge - 12*time.Hour))
	before, err := s.Candles(ctx, "usd", candleSince, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Run(ctx, false, 0); err != nil {
		t.Fatal(err)
	}
	after, err := s.Candles(ctx, "usd", candleSince, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != len(after) {
		t.Fatalf("candle count changed by rolling: %d -> %d\n%+v\n%+v", len(before), len(after), before, after)
	}
	for i := range before {
		// Time drifts with the wall clock between the two calls; compare the prices.
		b, a := before[i], after[i]
		b.Time, a.Time = time.Time{}, time.Time{}
		if b != a {
			t.Errorf("candle %d changed by rolling: %+v -> %+v", i, before[i], after[i])
		}
	}
	first := after[0]
	if first.Open != 100 || first.High != 150 || first.Low != 80 || first.Close != 120 {
		t.Errorf("rolled candle = %+v, want 100/150/80/120 (open/high/low/close, not one price)", first)
	}

	// The same answer a Go fold of the original ticks gives.
	var want ohlc
	for i, p := range []float64{100, 150, 80, 120} {
		want = want.merge(tickOHLC(p, 0, 0, old.Add(time.Duration(i+1)*time.Minute)))
	}
	if first.Open != want.Open || first.High != want.High || first.Low != want.Low || first.Close != want.Close {
		t.Errorf("candle %+v differs from Go fold %+v", first, want)
	}

	// Untouched window: 24h range is exactly the two fresh prices.
	lo, hi, ok, err := s.DailyRange(ctx, "usd")
	if err != nil || !ok || lo != 200 || hi != 210 {
		t.Errorf("DailyRange = %v %v %v %v", lo, hi, ok, err)
	}
	// ... and over a window reaching into the rollup the extremes are real.
	lo2, hi2 := rolledExtremes(t, coll, "usd", old.Add(-time.Hour))
	if lo2 != 80 || hi2 != 210 {
		t.Errorf("extremes through rollup = %v..%v, want 80..210", lo2, hi2)
	}

	// History (raw): the raw-named key has only the raw doc; the canonical
	// "usd" points and its rollup are not raw ticks.
	recs, err := s.History(ctx, "usd", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Price != 5555 {
		t.Errorf("History(usd) = %+v, want only the raw tick", recs)
	}
	// A rolled raw key comes back as one record carrying the bucket.
	insertTicks(t, coll, []tick{
		{symbol: "kraw", price: 10, high: 12, updatedAt: "x", at: now.Add(-5 * 24 * time.Hour).Truncate(time.Hour).Add(time.Minute)},
		{symbol: "kraw", price: 14, low: 9, updatedAt: "x", at: now.Add(-5 * 24 * time.Hour).Truncate(time.Hour).Add(2 * time.Minute)},
	})
	if _, err := r.Run(ctx, false, 0); err != nil {
		t.Fatal(err)
	}
	recs, err = s.History(ctx, "kraw", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1 || recs[0].Granularity != historyGranHour || recs[0].Open != 10 || recs[0].Close != 14 ||
		recs[0].High != 14 || recs[0].Low != 9 || recs[0].Count != 2 || math.IsNaN(recs[0].Price) {
		t.Errorf("History(kraw) = %+v", recs)
	}
}

// rolledExtremes applies DailyRange's expressions over an arbitrary window.
func rolledExtremes(t *testing.T, coll *mongo.Collection, symbol string, since time.Time) (lo, hi float64) {
	t.Helper()
	cur, err := coll.Aggregate(context.Background(), mongo.Pipeline{
		{{Key: "$match", Value: bson.M{"symbol": symbol, "kind": bson.M{"$ne": historyKindRaw}, "recorded_at": bson.M{"$gte": since}}}},
		{{Key: "$group", Value: bson.M{"_id": nil, "min": bson.M{"$min": readLowExpr}, "max": bson.M{"$max": readHighExpr}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out []struct{ Min, Max float64 }
	if err := cur.All(context.Background(), &out); err != nil || len(out) != 1 {
		t.Fatalf("extremes: %v %v", out, err)
	}
	return out[0].Min, out[0].Max
}

func TestRecordedPointsCarryKind(t *testing.T) {
	coll := testMongoCollection(t)
	s := NewStore(newTestStore(t).rdb, coll, nil)
	ctx := context.Background()
	s.RecordSymbolPrice(ctx, "usd", 1)
	s.recordHistory(ctx, map[string]Quote{"tgju_x": {Key: "tgju_x", Price: 2}})
	var sym, raw historyRecord
	if err := coll.FindOne(ctx, bson.M{"symbol": "usd"}).Decode(&sym); err != nil || sym.Kind != historyKindSymbol {
		t.Errorf("symbol point = %+v %v", sym, err)
	}
	if err := coll.FindOne(ctx, bson.M{"symbol": "tgju_x"}).Decode(&raw); err != nil || raw.Kind != historyKindRaw {
		t.Errorf("raw point = %+v %v", raw, err)
	}
}
