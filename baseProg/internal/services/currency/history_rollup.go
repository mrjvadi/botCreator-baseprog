package currency

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	"baseprog/internal/platform/diskcap"
)

// Tiered retention for the price_history collection.
//
// The collection grew without bound (~5M documents a day, 88% of them raw
// per-provider ticks nobody reads past a debug endpoint). Writes now fold
// into minute candles at ingestion (store.go, LAW-BASEPROG-CURRENCY-30),
// and once a day the roller below folds old points into coarser ones:
//
//	age < 24 hours                 one point per UTC minute (1m)
//	up to 30 days                  one point per UTC hour (1h)
//	older than 30 days             one point per UTC day (1d)
//	older than 400 days            deleted by the expires_at TTL index
//
// The full-resolution window is per kind (owner decision 2026-12-19):
// canonical symbol prices keep 1 day, raw ticks 12 hours. Older candles
// come from the hourly OHLC rollups, so hourly and coarser charts stay exact.
//
// A rolled point is a real OHLC record (open/high/low/close/count), not a
// single price, so Candles still gets correct candles out of it.
//
// # Kinds
//
// Two sorts of document share the collection and both use the `symbol`
// field. New documents carry an explicit `kind` ("raw" / "symbol"). The
// ~68M existing documents do not, and are told apart by shape: a canonical
// document is written by RecordSymbolPrice, which never has a provider
// timestamp, so its updated_at is empty; a raw tick copies the provider's
// updated_at. This is deliberately not catalog membership: a symbol deleted
// from the catalog (or a raw key that happens to be promoted into one)
// would flip class and change how long its history is kept. The known weak
// spot is a raw provider that reports no timestamp (alanchand can): its
// legacy ticks look canonical and are kept 7 days instead of 48 hours. That
// only costs disk; nothing is lost, because the rollup preserves OHLC.
//
// # Crash safety (no transactions: standalone MongoDB)
//
// Every rollup has a deterministic string _id built from (granularity,
// bucket start, kind, symbol), so writing it is an upsert with
// $setOnInsert: atomic per document, idempotent, and an existing rollup is
// never overwritten. The order is always
//
//  1. aggregate the originals of one bucket window,
//  2. upsert every rollup of that window,
//  3. only then delete the originals.
//
// A crash after 2 leaves originals plus their rollup. The rollup's first
// write already carries merged_srcs naming the source tier it folded
// (LAW-BASEPROG-CURRENCY-19/30), so the next run recognises the same fold,
// counts the originals as "already rolled" and just deletes them; it never
// folds them a second time and count stays exact. A different source tier
// of the same bucket (legacy ticks vs minute candles in transition hours)
// is not in merged_srcs yet and merges in exactly once. This relies on
// buckets being immutable once older than the cutoff, which the cutoffs
// guarantee (whole hours, and never inside the full-resolution window).
//
// String _ids sort before ObjectIds in BSON order, so rollups occupy their
// own contiguous stretch at the front of the _id index. Original documents
// are found with an ObjectId range (their _id embeds the insert time),
// which never touches rollups, and the oldest surviving original is one
// index seek away. No new index is needed.
const (
	historyKindRaw    = "raw"
	historyKindSymbol = "symbol"

	historyGranMinute = "1m"
	historyGranHour   = "1h"
	historyGranDay    = "1d"

	// Raw ticks are debug-only: at full resolution a week of them alone
	// would be ~3.5 GB.
	historyFullResRaw = 12 * time.Hour
	// Canonical symbol prices: every point for one day; the chart and the
	// price_changed event read older candles from the hourly rollups.
	historyFullResSymbol = 24 * time.Hour
	// Minute candles are kept this long before folding into hourly.
	historyMinuteRetention = 24 * time.Hour
	// Past this age the hourly points are folded into one per day.
	historyHourlyRetention = 30 * 24 * time.Hour
	// Nothing is kept past this age; expires_at + the TTL index enforce it.
	historyMaxRetention = 400 * 24 * time.Hour

	// A document's _id timestamp is taken a moment before or after its
	// recorded_at (whole seconds, and the driver stamps the id at insert
	// time). The _id range scan is widened by this much and the exact
	// bucket boundary is enforced on recorded_at.
	historyIDSlack = time.Minute

	rollupIDTimeLayout = "2006-01-02T15:04:05Z"
	rollupWriteChunk   = 500
)

var historyKinds = []string{historyKindRaw, historyKindSymbol}

// ---------------------------------------------------------------------------
// Pure helpers (no database).

// historyFullRes is how long a kind keeps every point.
func historyFullRes(kind string) time.Duration {
	if kind == historyKindRaw {
		return historyFullResRaw
	}
	return historyFullResSymbol
}

// rollupCutoffs are the instants below which a point is eligible for the
// hourly / daily tier. Both are floored to a whole bucket so only complete
// buckets are ever rolled.
type rollupCutoffs struct{ hour, day time.Time }

func rollupCutoffsFor(kind string, now time.Time) rollupCutoffs {
	now = now.UTC()
	return rollupCutoffs{
		hour: now.Add(-historyFullRes(kind)).Truncate(time.Hour),
		day:  now.Add(-historyHourlyRetention).Truncate(24 * time.Hour),
	}
}

// tierFor is the granularity a point recorded at t belongs to at time now:
// "1m" (the write-time candle), "1h" or "1d". The edges are strict: a
// point exactly at a cutoff is still in the newer tier. kind no longer
// matters — raw and symbol share the same tiers since minute candles
// replaced per-tick writes; it stays for the legacy full-res windows.
func tierFor(kind string, t, now time.Time) string {
	c := rollupCutoffsFor(kind, now)
	switch {
	case t.Before(c.day):
		return historyGranDay
	case t.Before(now.UTC().Add(-historyMinuteRetention).Truncate(time.Hour)):
		return historyGranHour
	}
	return historyGranMinute
}

// bucketStart is the UTC start of the bucket t falls in.
func bucketStart(t time.Time, gran string) time.Time {
	switch gran {
	case historyGranDay:
		return t.UTC().Truncate(24 * time.Hour)
	case historyGranMinute:
		return t.UTC().Truncate(time.Minute)
	}
	return t.UTC().Truncate(time.Hour)
}

func bucketWidth(gran string) time.Duration {
	switch gran {
	case historyGranDay:
		return 24 * time.Hour
	case historyGranMinute:
		return time.Minute
	}
	return time.Hour
}

// classifyKind decides raw vs canonical for a stored document. An explicit
// kind wins; an unmarked (legacy) document is canonical when its updated_at
// is empty or missing. originalsFilter's Mongo predicate mirrors this
// exactly — keep them in step.
func classifyKind(kind, updatedAt string) string {
	if kind != "" {
		return kind
	}
	if updatedAt == "" {
		return historyKindSymbol
	}
	return historyKindRaw
}

// ohlc is a mergeable summary of a run of points. A single tick is a
// one-point ohlc; an hourly rollup is the merge of its ticks; a daily
// rollup is the merge of its hours.
type ohlc struct {
	Open, High, Low, Close float64
	Count                  int64
	OpenAt, CloseAt        time.Time
}

// tickOHLC reads one original tick. high/low count only when real (> 0);
// otherwise the tick's own price stands in — raw providers often send 0.
func tickOHLC(price, high, low float64, at time.Time) ohlc {
	h, l := price, price
	if high > 0 {
		h = high
	}
	if low > 0 {
		l = low
	}
	return ohlc{Open: price, High: h, Low: l, Close: price, Count: 1, OpenAt: at, CloseAt: at}
}

// merge folds b into a. Open comes from whichever starts first, Close from
// whichever ends last (ties keep a), High/Low are the extremes, counts add.
func (a ohlc) merge(b ohlc) ohlc {
	if a.Count == 0 {
		return b
	}
	if b.Count == 0 {
		return a
	}
	out := a
	if b.OpenAt.Before(a.OpenAt) {
		out.Open, out.OpenAt = b.Open, b.OpenAt
	}
	if b.CloseAt.After(a.CloseAt) {
		out.Close, out.CloseAt = b.Close, b.CloseAt
	}
	if b.High > out.High {
		out.High = b.High
	}
	if b.Low < out.Low {
		out.Low = b.Low
	}
	out.Count += b.Count
	return out
}

// asOHLC is how any stored document reads to a candle consumer: a rollup
// contributes its own open/high/low/close, an original tick its price.
// The Mongo expressions in Candles/DailyRange implement the same rule.
func (r historyRecord) asOHLC() ohlc {
	if r.Granularity == "" {
		return tickOHLC(r.Price, r.High, r.Low, r.RecordedAt)
	}
	n := r.Count
	if n < 1 {
		n = 1
	}
	return ohlc{Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Count: n, OpenAt: r.RecordedAt, CloseAt: r.RecordedAt}
}

// rollupID is the deterministic _id of a rollup. Strings sort before
// ObjectIds, so every rollup lives ahead of every original in the _id
// index, and within a granularity they sort by bucket time.
func rollupID(gran string, start time.Time, kind, symbol string) string {
	return rollupIDPrefix(gran, start) + "|" + kind + "|" + symbol
}

func rollupIDPrefix(gran string, t time.Time) string {
	return gran + "|" + t.UTC().Format(rollupIDTimeLayout)
}

// rollupDoc is what gets stored for a folded bucket. price mirrors close so
// anything that only knows the original schema still reads a sensible value.
type rollupDoc struct {
	ID          string    `bson:"_id"`
	Symbol      string    `bson:"symbol"`
	Kind        string    `bson:"kind"`
	Granularity string    `bson:"granularity"`
	Price       float64   `bson:"price"`
	Open        float64   `bson:"open"`
	High        float64   `bson:"high"`
	Low         float64   `bson:"low"`
	Close       float64   `bson:"close"`
	Count       int64     `bson:"count"`
	OpenAt      time.Time `bson:"open_at,omitempty"`
	CloseAt     time.Time `bson:"close_at,omitempty"`
	RecordedAt  time.Time `bson:"recorded_at"`
	ExpiresAt   time.Time `bson:"expires_at,omitempty"`
	// MergedSrcs names every source tier already folded into this
	// document ("tick" / "1m" / "1h"). It is written on the FIRST write,
	// not only on a later merge: that is what makes a re-run after a
	// crash between writing the rollup and deleting its sources a true
	// no-op instead of a second fold that inflates count.
	MergedSrcs []string `bson:"merged_srcs,omitempty"`
}

// mergedSrcName is the merged_srcs marker for a source tier; legacy
// original ticks have no granularity, so they are "tick".
func mergedSrcName(srcGran string) string {
	if srcGran == "" {
		return "tick"
	}
	return srcGran
}

func hasMergedSrc(srcs []string, srcGran string) bool {
	src := mergedSrcName(srcGran)
	for _, s := range srcs {
		if s == src {
			return true
		}
	}
	return false
}

func newRollupDoc(symbol, kind, gran string, start time.Time, o ohlc, srcGran string) rollupDoc {
	return rollupDoc{
		ID: rollupID(gran, start, kind, symbol), Symbol: symbol, Kind: kind, Granularity: gran,
		Price: o.Close, Open: o.Open, High: o.High, Low: o.Low, Close: o.Close, Count: o.Count,
		OpenAt: o.OpenAt, CloseAt: o.CloseAt, RecordedAt: start.UTC(),
		ExpiresAt:  start.UTC().Add(historyMaxRetention),
		MergedSrcs: []string{mergedSrcName(srcGran)},
	}
}

// ---------------------------------------------------------------------------
// Mongo filters and pipelines.

// kindClause is the Mongo predicate for classifyKind, for ORIGINAL ticks.
func kindClause(kind string) bson.M {
	if kind == historyKindRaw {
		return bson.M{"$or": bson.A{
			bson.M{"kind": historyKindRaw},
			bson.M{"kind": bson.M{"$exists": false}, "updated_at": bson.M{"$nin": bson.A{nil, ""}}},
		}}
	}
	return bson.M{"$or": bson.A{
		bson.M{"kind": historyKindSymbol},
		bson.M{"kind": bson.M{"$exists": false}, "updated_at": bson.M{"$in": bson.A{nil, ""}}},
	}}
}

// originalsFilter selects the original ticks of one kind whose recorded_at
// is in [start, end). The _id range is what the scan runs on (hinted); the
// recorded_at bounds make the bucket exact. upTo, if non-zero, caps _id so
// a delete can only remove documents the aggregation could have seen.
func originalsFilter(kind string, start, end time.Time, upTo bson.ObjectID) bson.M {
	idr := bson.M{
		"$gte": bson.NewObjectIDFromTimestamp(start.Add(-historyIDSlack)),
		"$lt":  bson.NewObjectIDFromTimestamp(end.Add(historyIDSlack)),
	}
	if !upTo.IsZero() {
		idr["$lte"] = upTo
	}
	f := kindClause(kind)
	f["_id"] = idr
	f["recorded_at"] = bson.M{"$gte": start, "$lt": end}
	f["granularity"] = bson.M{"$exists": false}
	return f
}

// granFilter selects the rollups of one granularity and kind inside
// [start, end) — minute candles folding into an hour, hourly into a day.
func granFilter(gran, kind string, start, end time.Time) bson.M {
	return bson.M{
		"_id":         bson.M{"$gte": rollupIDPrefix(gran, start), "$lt": rollupIDPrefix(gran, end)},
		"granularity": gran,
		"kind":        kind,
		"recorded_at": bson.M{"$gte": start, "$lt": end},
	}
}

func hourlyFilter(kind string, start, end time.Time) bson.M {
	return granFilter(historyGranHour, kind, start, end)
}

var idHint = bson.D{{Key: "_id", Value: 1}}

// foldTicksPipeline folds original ticks into one row per symbol. $top /
// $bottom keep memory per group constant (no full sort of the window).
func foldTicksPipeline(match bson.M) mongo.Pipeline {
	sortBy := bson.D{{Key: "recorded_at", Value: 1}, {Key: "_id", Value: 1}}
	return mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{
			"_id":      "$symbol",
			"open":     bson.M{"$top": bson.M{"sortBy": sortBy, "output": "$price"}},
			"close":    bson.M{"$bottom": bson.M{"sortBy": sortBy, "output": "$price"}},
			"high":     bson.M{"$max": bson.M{"$cond": bson.A{bson.M{"$gt": bson.A{"$high", 0}}, "$high", "$price"}}},
			"low":      bson.M{"$min": bson.M{"$cond": bson.A{bson.M{"$gt": bson.A{"$low", 0}}, "$low", "$price"}}},
			"n":        bson.M{"$sum": 1},
			"docs":     bson.M{"$sum": 1},
			"open_at":  bson.M{"$min": "$recorded_at"},
			"close_at": bson.M{"$max": "$recorded_at"},
			"max_id":   bson.M{"$max": "$_id"},
		}}},
	}
}

// foldHoursPipeline folds finer rollups (minute candles into an hour,
// hourly into a day) into one row per symbol. Ordering is by bucket
// start (recorded_at): minute candles carry no open_at/close_at, and
// bucket order is exactly open/close order for non-overlapping buckets.
func foldHoursPipeline(match bson.M) mongo.Pipeline {
	return mongo.Pipeline{
		{{Key: "$match", Value: match}},
		{{Key: "$group", Value: bson.M{
			"_id":      "$symbol",
			"open":     bson.M{"$top": bson.M{"sortBy": bson.D{{Key: "recorded_at", Value: 1}}, "output": "$open"}},
			"close":    bson.M{"$bottom": bson.M{"sortBy": bson.D{{Key: "recorded_at", Value: 1}}, "output": "$close"}},
			"high":     bson.M{"$max": "$high"},
			"low":      bson.M{"$min": "$low"},
			"n":        bson.M{"$sum": "$count"},
			"docs":     bson.M{"$sum": 1},
			"open_at":  bson.M{"$min": "$recorded_at"},
			"close_at": bson.M{"$max": "$recorded_at"},
		}}},
	}
}

type foldRow struct {
	Symbol  string        `bson:"_id"`
	Open    float64       `bson:"open"`
	Close   float64       `bson:"close"`
	High    float64       `bson:"high"`
	Low     float64       `bson:"low"`
	N       int64         `bson:"n"`    // points folded in
	Docs    int64         `bson:"docs"` // documents read
	OpenAt  time.Time     `bson:"open_at"`
	CloseAt time.Time     `bson:"close_at"`
	MaxID   bson.ObjectID `bson:"max_id"`
}

func (r foldRow) ohlc() ohlc {
	return ohlc{Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Count: r.N, OpenAt: r.OpenAt, CloseAt: r.CloseAt}
}

// Reader-side Mongo expressions: how Candles / DailyRange see a document
// that may be an original tick or a rollup. Mirrors historyRecord.asOHLC.
var (
	readOpenExpr = bson.M{"$ifNull": bson.A{"$open", "$price"}}
	readHighExpr = bson.M{"$cond": bson.A{bson.M{"$gt": bson.A{"$high", 0}}, "$high", "$price"}}
	readLowExpr  = bson.M{"$cond": bson.A{bson.M{"$gt": bson.A{"$low", 0}}, "$low", "$price"}}
)

// ---------------------------------------------------------------------------
// Reporting.

type tierStats struct {
	Buckets         int64 `json:"buckets"`          // hour/day windows that had documents
	Examined        int64 `json:"examined"`         // documents read
	Rolled          int64 `json:"rolled"`           // documents folded into a newly written rollup
	AlreadyRolled   int64 `json:"already_rolled"`   // leftovers of a rollup that already existed (crashed earlier run)
	Deleted         int64 `json:"deleted"`          // documents removed (dry run: would be)
	RollupsWritten  int64 `json:"rollups_written"`  // dry run: would be
	RollupsExisting int64 `json:"rollups_existing"` // already present, left untouched
	Skipped         int64 `json:"skipped"`          // day windows postponed because unrolled ticks remain

	TopSymbols []symbolCount `json:"top_symbols,omitempty"`
	counts     map[string]int64
}

type symbolCount struct {
	Symbol string `json:"symbol"`
	Docs   int64  `json:"docs"`
}

type rollupReport struct {
	DryRun     bool                  `json:"dry_run"`
	Running    bool                  `json:"running"`
	Truncated  bool                  `json:"truncated,omitempty"` // stopped at max_buckets
	StartedAt  time.Time             `json:"started_at"`
	FinishedAt *time.Time            `json:"finished_at,omitempty"`
	DurationMS int64                 `json:"duration_ms"`
	Progress   string                `json:"progress,omitempty"`
	Error      string                `json:"error,omitempty"`
	Tiers      map[string]*tierStats `json:"tiers"`
}

func (r *rollupReport) tier(kind, gran string) *tierStats {
	key := kind + "/" + gran
	t := r.Tiers[key]
	if t == nil {
		t = &tierStats{counts: map[string]int64{}}
		r.Tiers[key] = t
	}
	return t
}

// ---------------------------------------------------------------------------
// The roller.

var errRollupBusy = errors.New("a history rollup is already running")

type historyRoller struct {
	coll *mongo.Collection
	now  func() time.Time

	mu     sync.Mutex
	report *rollupReport // the current run, or the last finished one
}

func newHistoryRoller(coll *mongo.Collection) *historyRoller {
	return &historyRoller{coll: coll, now: time.Now}
}

// begin claims the single run slot.
func (h *historyRoller) begin(dry bool) (*rollupReport, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.report != nil && h.report.Running {
		return nil, errRollupBusy
	}
	h.report = &rollupReport{DryRun: dry, Running: true, StartedAt: h.now().UTC(), Tiers: map[string]*tierStats{}}
	return h.report, nil
}

// with runs f on the live report under the lock.
func (h *historyRoller) with(f func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	f()
}

// snapshot returns a JSON-safe copy of the current/last report, nil if none.
func (h *historyRoller) snapshot() *rollupReport {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.report == nil {
		return nil
	}
	cp := *h.report
	cp.Tiers = make(map[string]*tierStats, len(h.report.Tiers))
	for k, t := range h.report.Tiers {
		tc := *t
		tc.TopSymbols = topSymbols(t.counts, 10)
		cp.Tiers[k] = &tc
	}
	if cp.Running {
		cp.DurationMS = h.now().Sub(cp.StartedAt).Milliseconds()
	}
	return &cp
}

func topSymbols(counts map[string]int64, n int) []symbolCount {
	out := make([]symbolCount, 0, len(counts))
	for s, c := range counts {
		out = append(out, symbolCount{s, c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Docs != out[j].Docs {
			return out[i].Docs > out[j].Docs
		}
		return out[i].Symbol < out[j].Symbol
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// Run performs one rollup pass, synchronously. maxBuckets > 0 stops after
// that many non-empty hour/day windows (a supervised, incremental first
// run); 0 means no limit. In dry-run mode nothing is written or deleted.
func (h *historyRoller) Run(ctx context.Context, dry bool, maxBuckets int) (*rollupReport, error) {
	rep, err := h.begin(dry)
	if err != nil {
		return nil, err
	}
	// Distributed lock (B2-P2-06): the in-process mutex cannot stop a
	// second replica; a lock document with expiry can.
	release := func() {}
	if !dry && h.coll != nil {
		rel, lerr := h.acquireDistributedLock(ctx)
		if lerr != nil {
			h.with(func() { rep.Running = false; rep.Error = lerr.Error() })
			return h.snapshot(), lerr
		}
		release = rel
	}
	defer release()
	err = h.execute(ctx, rep, dry, maxBuckets)
	h.with(func() {
		fin := h.now().UTC()
		rep.Running = false
		rep.FinishedAt = &fin
		rep.DurationMS = fin.Sub(rep.StartedAt).Milliseconds()
		rep.Progress = ""
		if err != nil {
			rep.Error = err.Error()
		}
	})
	snap := h.snapshot()
	log.Printf("history-rollup: finished dry_run=%v in %dms err=%v %s", dry, snap.DurationMS, err, snap.summary())
	return snap, err
}

func (r *rollupReport) summary() string {
	keys := make([]string, 0, len(r.Tiers))
	for k := range r.Tiers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	s := ""
	for _, k := range keys {
		t := r.Tiers[k]
		s += fmt.Sprintf("[%s examined=%d rolled=%d already=%d deleted=%d rollups_written=%d existing=%d skipped=%d] ",
			k, t.Examined, t.Rolled, t.AlreadyRolled, t.Deleted, t.RollupsWritten, t.RollupsExisting, t.Skipped)
	}
	return s
}

type rollBudget struct {
	limit, used int
}

func (b *rollBudget) exhausted() bool { return b.limit > 0 && b.used >= b.limit }

func (h *historyRoller) execute(ctx context.Context, rep *rollupReport, dry bool, maxBuckets int) error {
	now := h.now().UTC()
	budget := &rollBudget{limit: maxBuckets}

	// ---- hourly tier: originals -> hourly rollups, oldest hour first.
	first, ok, err := h.oldestOriginal(ctx)
	if err != nil {
		return err
	}
	if ok {
		start := first.Timestamp().UTC().Add(-historyIDSlack).Truncate(time.Hour)
		rawC, symC := rollupCutoffsFor(historyKindRaw, now), rollupCutoffsFor(historyKindSymbol, now)
		limit := rawC.hour
		if symC.hour.After(limit) {
			limit = symC.hour
		}
		for hr := start; hr.Before(limit); hr = hr.Add(time.Hour) {
			for _, kind := range historyKinds {
				if err := ctx.Err(); err != nil {
					return err
				}
				if hr.Add(time.Hour).After(rollupCutoffsFor(kind, now).hour) {
					continue // this hour is not entirely older than the kind's full-resolution window
				}
				if budget.exhausted() {
					h.with(func() { rep.Truncated = true })
					return nil
				}
				h.with(func() { rep.Progress = fmt.Sprintf("hourly %s %s", kind, hr.Format(rollupIDTimeLayout)) })
				did, err := h.rollWindow(ctx, rep, dry, kind, historyGranHour, hr)
				if err != nil {
					return fmt.Errorf("hourly %s %s: %w", kind, hr.Format(rollupIDTimeLayout), err)
				}
				if did {
					budget.used++
				}
			}
		}
	}

	// ---- minute tier: minute candles -> hourly rollups, oldest hour first.
	oldestMinute, ok, err := h.oldestGran(ctx, historyGranMinute)
	if err != nil {
		return err
	}
	if ok {
		limit := now.Add(-historyMinuteRetention).Truncate(time.Hour)
		for hr := oldestMinute.Truncate(time.Hour); hr.Before(limit); hr = hr.Add(time.Hour) {
			for _, kind := range historyKinds {
				if err := ctx.Err(); err != nil {
					return err
				}
				if budget.exhausted() {
					h.with(func() { rep.Truncated = true })
					return nil
				}
				h.with(func() { rep.Progress = fmt.Sprintf("minute->hourly %s %s", kind, hr.Format(rollupIDTimeLayout)) })
				did, err := h.rollWindowFrom(ctx, rep, dry, kind, historyGranHour, historyGranMinute, hr)
				if err != nil {
					return fmt.Errorf("minute->hourly %s %s: %w", kind, hr.Format(rollupIDTimeLayout), err)
				}
				if did {
					budget.used++
				}
			}
		}
	}

	// ---- daily tier: hourly rollups -> daily rollups, oldest day first.
	oldestHour, ok, err := h.oldestHourly(ctx)
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	dayLimit := rollupCutoffsFor(historyKindSymbol, now).day // same for both kinds
	for d := oldestHour.Truncate(24 * time.Hour); !d.Add(24 * time.Hour).After(dayLimit); d = d.Add(24 * time.Hour) {
		for _, kind := range historyKinds {
			if err := ctx.Err(); err != nil {
				return err
			}
			if budget.exhausted() {
				h.with(func() { rep.Truncated = true })
				return nil
			}
			h.with(func() { rep.Progress = fmt.Sprintf("daily %s %s", kind, d.Format(rollupIDTimeLayout)) })
			did, err := h.rollWindow(ctx, rep, dry, kind, historyGranDay, d)
			if err != nil {
				return fmt.Errorf("daily %s %s: %w", kind, d.Format(rollupIDTimeLayout), err)
			}
			if did {
				budget.used++
			}
		}
	}
	return nil
}

// oldestOriginal returns the oldest surviving original document's _id. The
// range is bounded to the ObjectId type, so the rollups (string ids) are
// never visited and this is one index seek.
func (h *historyRoller) oldestOriginal(ctx context.Context) (bson.ObjectID, bool, error) {
	var d struct {
		ID bson.ObjectID `bson:"_id"`
	}
	err := h.coll.FindOne(ctx, bson.M{"_id": bson.M{"$gte": bson.NilObjectID}},
		options.FindOne().SetSort(idHint).SetHint(idHint).SetProjection(bson.M{"_id": 1})).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return bson.NilObjectID, false, nil
	}
	return d.ID, err == nil, err
}

// oldestHourly returns the bucket start of the oldest hourly rollup.
func (h *historyRoller) oldestHourly(ctx context.Context) (time.Time, bool, error) {
	return h.oldestGran(ctx, historyGranHour)
}

// oldestGran returns the bucket start of the oldest rollup of a granularity.
func (h *historyRoller) oldestGran(ctx context.Context, gran string) (time.Time, bool, error) {
	var d struct {
		RecordedAt time.Time `bson:"recorded_at"`
	}
	err := h.coll.FindOne(ctx, bson.M{"_id": bson.M{"$gte": gran + "|", "$lt": gran + "}"}},
		options.FindOne().SetSort(idHint).SetHint(idHint).SetProjection(bson.M{"recorded_at": 1})).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return time.Time{}, false, nil
	}
	return d.RecordedAt.UTC(), err == nil, err
}

// rollWindow folds one (kind, bucket) window into rollups and deletes what
// it folded. gran is the TARGET granularity: "1h" folds original ticks of
// the hour starting at start, "1d" folds the hourly rollups of the day.
// Reports whether the window held anything.
func (h *historyRoller) rollWindow(ctx context.Context, rep *rollupReport, dry bool, kind, gran string, start time.Time) (bool, error) {
	srcGran := historyGranHour
	if gran == historyGranHour {
		srcGran = "" // legacy original ticks
	}
	return h.rollWindowFrom(ctx, rep, dry, kind, gran, srcGran, start)
}

// rollWindowFrom folds one (kind, bucket) window of srcGran documents
// ("" = legacy original ticks, "1m" = minute candles, "1h" = hourly)
// into gran rollups and deletes what it folded.
func (h *historyRoller) rollWindowFrom(ctx context.Context, rep *rollupReport, dry bool, kind, gran, srcGran string, start time.Time) (bool, error) {
	end := start.Add(bucketWidth(gran))

	var (
		pipeline  mongo.Pipeline
		srcFilter func(upTo bson.ObjectID) bson.M
	)
	if srcGran == "" {
		srcFilter = func(upTo bson.ObjectID) bson.M { return originalsFilter(kind, start, end, upTo) }
		pipeline = foldTicksPipeline(srcFilter(bson.NilObjectID))
	} else {
		srcFilter = func(bson.ObjectID) bson.M { return granFilter(srcGran, kind, start, end) }
		pipeline = foldHoursPipeline(srcFilter(bson.NilObjectID))
	}

	cur, err := h.coll.Aggregate(ctx, pipeline, options.Aggregate().SetAllowDiskUse(true).SetHint(idHint))
	if err != nil {
		return false, err
	}
	var rows []foldRow
	if err := cur.All(ctx, &rows); err != nil {
		return false, err
	}
	if len(rows) == 0 {
		return false, nil
	}

	if gran == historyGranDay {
		// A day is built from hourly points, so every original of the day
		// must already be in one. If some remain (an hour failed earlier
		// this run), leave the day for the next run.
		left, err := h.coll.CountDocuments(ctx, originalsFilter(kind, start, end, bson.NilObjectID),
			options.Count().SetLimit(1).SetHint(idHint))
		if err != nil {
			return false, err
		}
		if left == 0 {
			left, err = h.coll.CountDocuments(ctx, granFilter(historyGranMinute, kind, start, end),
				options.Count().SetLimit(1).SetHint(idHint))
			if err != nil {
				return false, err
			}
		}
		if left > 0 {
			h.with(func() { rep.tier(kind, gran).Skipped++ })
			return true, nil
		}
	}

	ids := make([]string, len(rows))
	var maxID bson.ObjectID
	for i, r := range rows {
		ids[i] = rollupID(gran, start, kind, r.Symbol)
		if bytes.Compare(r.MaxID[:], maxID[:]) > 0 {
			maxID = r.MaxID
		}
	}
	existing, err := h.existingRollups(ctx, ids)
	if err != nil {
		return false, err
	}

	var (
		examined, rolled, already int64
		toWrite                   []mongo.WriteModel
		existingN                 int64
	)
	counts := make(map[string]int64, len(rows))
	for i, r := range rows {
		examined += r.Docs
		counts[r.Symbol] += r.Docs
		doc := newRollupDoc(r.Symbol, kind, gran, start, r.ohlc(), srcGran)
		if srcs, ok := existing[ids[i]]; ok {
			// The bucket already has a rollup — either a crashed earlier
			// run of this same fold, or the other source tier of the same
			// bucket (legacy ticks and minute candles overlap in the
			// transition hours).
			existingN++
			if hasMergedSrc(srcs, srcGran) {
				// This exact fold is already in the rollup (its marker
				// was written with the rollup itself): a true no-op.
				// Only the leftover sources are deleted below.
				already += r.Docs
				continue
			}
			rolled += r.Docs
			toWrite = append(toWrite, mergeRollupModel(doc, srcGran))
			continue
		}
		rolled += r.Docs
		// First write: doc already carries merged_srcs for srcGran, so
		// a crash after this write and before the delete below re-runs
		// as the no-op branch above, never as a second fold.
		toWrite = append(toWrite, mongo.NewUpdateOneModel().
			SetFilter(bson.M{"_id": doc.ID}).SetUpdate(bson.M{"$setOnInsert": doc}).SetUpsert(true))
	}

	var written, deleted int64
	if dry {
		written, deleted = int64(len(toWrite)), examined
	} else {
		// 1. rollups first ...
		for i := 0; i < len(toWrite); i += rollupWriteChunk {
			j := min(i+rollupWriteChunk, len(toWrite))
			// LAW-BASEPROG-DISK-01: a rollup write that would cross
			// the cap is rejected before writing; originals stay
			// untouched, exactly like a BulkWrite failure.
			if err := diskcap.CheckMongoCached(ctx, h.coll.Database(), int64(j-i)*512); err != nil {
				return false, fmt.Errorf("writing rollups (originals left untouched): %w", err)
			}
			res, err := h.coll.BulkWrite(ctx, toWrite[i:j], options.BulkWrite().SetOrdered(false))
			if err != nil {
				return false, fmt.Errorf("writing rollups (originals left untouched): %w", err)
			}
			written += res.UpsertedCount + res.ModifiedCount
		}
		// 2. ... and only then the sources they replace.
		res, err := h.coll.DeleteMany(ctx, srcFilter(maxID), options.DeleteMany().SetHint(idHint))
		if err != nil {
			return false, fmt.Errorf("deleting folded documents (rollups are written; safe to re-run): %w", err)
		}
		deleted = res.DeletedCount
	}

	h.with(func() {
		t := rep.tier(kind, gran)
		t.Buckets++
		t.Examined += examined
		t.Rolled += rolled
		t.AlreadyRolled += already
		t.RollupsWritten += written
		t.RollupsExisting += existingN
		t.Deleted += deleted
		for s, c := range counts {
			t.counts[s] += c
		}
	})
	return true, nil
}

// mergeRollupModel folds doc's OHLC into an existing rollup of the same
// bucket, once per source tier (see rollWindowFrom).
func mergeRollupModel(doc rollupDoc, srcGran string) mongo.WriteModel {
	src := mergedSrcName(srcGran)
	closeExpr := bson.M{"$cond": bson.A{bson.M{"$gte": bson.A{"$close_at", doc.CloseAt}}, "$close", doc.Close}}
	return mongo.NewUpdateOneModel().
		SetFilter(bson.M{"_id": doc.ID, "merged_srcs": bson.M{"$nin": bson.A{src}}}).
		SetUpdate(mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{
			"open":     bson.M{"$cond": bson.A{bson.M{"$lte": bson.A{"$open_at", doc.OpenAt}}, "$open", doc.Open}},
			"open_at":  bson.M{"$min": bson.A{"$open_at", doc.OpenAt}},
			"close":    closeExpr,
			"price":    closeExpr,
			"close_at": bson.M{"$max": bson.A{"$close_at", doc.CloseAt}},
			"high":     bson.M{"$max": bson.A{"$high", doc.High}},
			"low":      bson.M{"$min": bson.A{"$low", doc.Low}},
			"count":    bson.M{"$add": bson.A{"$count", doc.Count}},
			"merged_srcs": bson.M{"$concatArrays": bson.A{
				bson.M{"$ifNull": bson.A{"$merged_srcs", bson.A{}}}, bson.A{src}}},
		}}}})
}

// existingRollups returns, per existing rollup id, the source tiers
// already folded into it (merged_srcs; empty for a document written
// before the marker existed). Presence in the map means the rollup
// exists; the slice decides no-op vs merge in rollWindowFrom.
func (h *historyRoller) existingRollups(ctx context.Context, ids []string) (map[string][]string, error) {
	out := make(map[string][]string)
	for i := 0; i < len(ids); i += 5000 {
		j := min(i+5000, len(ids))
		cur, err := h.coll.Find(ctx, bson.M{"_id": bson.M{"$in": ids[i:j]}},
			options.Find().SetProjection(bson.M{"_id": 1, "merged_srcs": 1}))
		if err != nil {
			return nil, err
		}
		var got []struct {
			ID         string   `bson:"_id"`
			MergedSrcs []string `bson:"merged_srcs"`
		}
		if err := cur.All(ctx, &got); err != nil {
			return nil, err
		}
		for _, g := range got {
			out[g.ID] = g.MergedSrcs
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Agent and endpoint.

const (
	historyRollupInterval = 24 * time.Hour
	// historyRollupRunTimeout caps one operator-triggered rollup run.
	historyRollupRunTimeout = 30 * time.Minute
	// The scheduler runs every agent once at start-up. A restart must not
	// re-trigger a full pass, so a successful run within this window is
	// remembered in Redis and the next start skips.
	historyRollupMinGap = 20 * time.Hour
	historyRollupKey    = "currency:history_rollup:last_run"
)

// historyRollupAgent is the daily trigger for historyRoller. It is only
// registered when CURRENCY_HISTORY_ROLLUP_ENABLED is set; the internal
// history-rollup endpoint works regardless.
type historyRollupAgent struct {
	svc *Service
}

func (a *historyRollupAgent) Name() string            { return "history-rollup" }
func (a *historyRollupAgent) Interval() time.Duration { return historyRollupInterval }

func (a *historyRollupAgent) Run(ctx context.Context) error {
	roller := a.svc.rollup
	if roller == nil {
		return nil
	}
	rdb := a.svc.store.rdb
	if v, err := rdb.Get(ctx, historyRollupKey).Time(); err == nil && time.Since(v) < historyRollupMinGap {
		return nil
	}
	_, err := roller.Run(ctx, false, 0)
	if errors.Is(err, errRollupBusy) {
		return nil // an operator-triggered run is in progress
	}
	if err != nil {
		return err
	}
	rdb.Set(ctx, historyRollupKey, time.Now().UTC().Format(time.RFC3339Nano), 0)
	return nil
}

// historyRollup is the internal ops endpoint.
//
//	{"dry_run":true}                start a dry run (the default when dry_run is omitted)
//	{"dry_run":false}               start a real run
//	{"dry_run":false,"max_buckets":24}  real run, stop after 24 non-empty hour/day windows
//	{"status":true}                 report the running or last finished run
//
// A run can take long on a big collection, so it runs in the background and
// the request returns at once; poll with {"status":true}.
func (s *Service) historyRollup(ctx context.Context, req []byte) ([]byte, error) {
	if s.rollup == nil {
		return nil, errHistoryUnavailable
	}
	var body struct {
		DryRun     *bool       `json:"dry_run"`
		Status     bool        `json:"status"`
		MaxBuckets flexibleInt `json:"max_buckets"`
		Reason     string      `json:"reason"`
		Confirm    bool        `json:"confirm"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	// Bounded by default (LAW-BASEPROG-INTERNAL-12): an omitted cap
	// is the default cap, never unlimited, and a real (non-dry) run
	// requires a reason recorded with the operator audit.
	const defaultMaxBuckets = 10000
	const hardMaxBuckets = 100000
	if body.MaxBuckets < 0 || body.MaxBuckets > hardMaxBuckets {
		return nil, fmt.Errorf("%w: \"max_buckets\" must be between 0 and %d", core.ErrBadRequest, hardMaxBuckets)
	}
	if body.MaxBuckets == 0 {
		body.MaxBuckets = defaultMaxBuckets
	}
	if body.DryRun != nil && !*body.DryRun && (body.Reason == "" || !body.Confirm) {
		return nil, fmt.Errorf("%w: a real rollup requires \"reason\" and \"confirm\":true", core.ErrBadRequest)
	}
	if body.Status {
		return json.Marshal(map[string]any{"report": s.rollup.snapshot()})
	}
	dry := body.DryRun == nil || *body.DryRun
	if snap := s.rollup.snapshot(); snap != nil && snap.Running {
		return nil, fmt.Errorf("%w: %v", core.ErrBadRequest, errRollupBusy)
	}
	go func() {
		// Detached from the request (it is answered long before this
		// ends) but not unbounded: a hard timeout caps the run, and
		// max_buckets caps its work.
		ctx, cancel := context.WithTimeout(context.Background(), historyRollupRunTimeout)
		defer cancel()
		if _, err := s.rollup.Run(ctx, dry, int(body.MaxBuckets)); err != nil && !errors.Is(err, errRollupBusy) {
			log.Printf("history-rollup: %v", err)
		}
	}()
	return json.Marshal(map[string]any{"started": true, "dry_run": dry, "max_buckets": int(body.MaxBuckets)})
}

func newRollup(coll *mongo.Collection) *historyRoller {
	if coll == nil {
		return nil
	}
	return newHistoryRoller(coll)
}

func (h *historyRoller) acquireDistributedLock(ctx context.Context) (func(), error) {
	lockColl := h.coll.Database().Collection("history_rollup_lock")
	now := h.now().UTC()
	doc := bson.M{"_id": "rollup", "acquired_at": now, "expires_at": now.Add(2 * time.Hour)}
	if _, err := lockColl.InsertOne(ctx, doc); err != nil {
		// Expired lock may be taken over exactly once.
		res, derr := lockColl.DeleteOne(ctx, bson.M{"_id": "rollup", "expires_at": bson.M{"$lt": now}})
		if derr != nil || res.DeletedCount == 0 {
			return nil, errRollupBusy
		}
		if _, err := lockColl.InsertOne(ctx, doc); err != nil {
			return nil, errRollupBusy
		}
	}
	return func() {
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = lockColl.DeleteOne(rctx, bson.M{"_id": "rollup", "acquired_at": now})
	}, nil
}
