package currency

import (
	"context"
	"math"
	"time"
)

// tehranLocation is tgju's own timestamp zone (Iran Standard Time,
// UTC+3:30, no DST since Iran abolished it) — NOT the process's own
// location. This matters because the production container runs UTC
// (Dockerfile installs tzdata but sets no TZ), while tgju's raw "ts"
// field is always a Tehran wall-clock string; parsing it against the
// process's UTC location previously shifted every tgju timestamp ~3.5h
// into the (apparent) future, flagging virtually every tgju quote
// quality="invalid"/future_timestamp. wallex/tabdeal's UpdatedAt is
// different: it's stamped via time.Now().Format(...) in the process's
// own location, so parsing THOSE against a hardcoded Tehran zone would
// introduce the identical bug in reverse — see assessTimestamp, which
// picks the zone based on which source produced the timestamp.
var tehranLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		// tzdata missing (e.g. a stripped test/build environment) — a
		// fixed +3:30 offset is exactly right anyway, since Iran has had
		// no DST since 2022; this is not a guess, just not zone-database-aware.
		return time.FixedZone("+0330", 3*60*60+30*60)
	}
	return loc
}()

// quality.go implements this domain's deterministic data-quality rules —
// deliberately simple, per the Data Hub brief's own guidance to start
// with rules that are easy to understand and test rather than a
// confidence-score model. Applied once, uniformly, to every ingested
// quote regardless of provider (agent.go's snapshotAgent, wallex_ws.go,
// tabdeal_ws.go all call applyQuality right before Store.UpsertAll) —
// this is also where Quote.Source gets stamped, since every ingestion
// site needs to set both at the same point anyway.

// qualityConfig is built directly from config.CurrencyConfig in
// service.go's New() — see Config.QualityFutureSkew/QualityJumpPct.
type qualityConfig struct {
	futureSkew time.Duration
	jumpPct    float64
}

// applyQuality validates and annotates a batch of freshly-parsed quotes
// before they reach Store.UpsertAll:
//   - zero/negative or non-finite (NaN/Inf) price — and non-finite
//     high/low/change — is dropped outright, never a legitimate price
//     for anything this service tracks.
//   - an unparseable/missing/too-far-future UpdatedAt is flagged
//     Quality="invalid" but the price is kept — the timestamp and price
//     are independently-sourced fields (see tgju.go's fetchAll), so a
//     bad timestamp says nothing about whether the price itself is
//     trustworthy.
//   - a jump beyond cfg.jumpPct versus the previously stored price is
//     flagged Quality="warning" but kept, unless a timestamp issue
//     already flagged this quote invalid (invalid is the stronger
//     signal, not overwritten by a weaker one).
//   - source is stamped on every surviving quote (lineage — see
//     tgju.go's Quote.Source doc comment).
//
// The previous-price read is a single plain Store.Get per key, not a Lua
// script: it's a single-key read with no compound write alongside it,
// and each raw key has exactly one writer (see store.go's redisLocation
// — one hash field per source), so there's no GET-then-SET race to
// guard against here, unlike UpsertAll's actual atomicity need (avoiding
// a race between the three *concurrent* writer agents deciding whether a
// price "changed").
func applyQuality(ctx context.Context, store *Store, source string, quotes map[string]Quote, cfg qualityConfig) map[string]Quote {
	now := time.Now()
	survivors := make(map[string]Quote, len(quotes))
	keys := make([]string, 0, len(quotes))
	for key, q := range quotes {
		// NaN/Inf in any numeric field is dropped like a non-positive
		// price: comparisons against NaN are all false, so it would
		// otherwise sail through every check below and poison
		// aggregates and the money gate (B2-P1-07).
		if !finiteQuote(q) {
			continue
		}
		q.Source = source
		assessTimestamp(source, q.UpdatedAt, cfg, now, &q)
		survivors[key] = q
		keys = append(keys, key)
	}

	// One pipelined round trip for every surviving quote's previous
	// price, instead of one sequential Store.Get per quote (see
	// PreviousPrices' doc comment) — a failure here degrades to "skip
	// jump-detection this cycle" rather than blocking ingestion, since
	// the previous-price comparison is purely informational.
	prevPrices, err := store.PreviousPrices(ctx, keys)
	if err != nil {
		return survivors
	}
	for key, q := range survivors {
		assessJump(prevPrices[key], &q, cfg)
		survivors[key] = q
	}
	return survivors
}

// assessTimestamp parses updatedAt in the zone it was actually written
// in: tgju's own "ts" field is always Tehran wall-clock time regardless
// of what zone this process runs in, while every other source
// (wallex/tabdeal) stamps UpdatedAt via time.Now().Format(...) in the
// process's own location — so only tgju gets the fixed Tehran zone,
// everything else keeps using now.Location() exactly as before.
func assessTimestamp(source, updatedAt string, cfg qualityConfig, now time.Time, q *Quote) {
	if updatedAt == "" {
		q.Quality, q.QualityReason = "invalid", "missing_timestamp"
		return
	}
	loc := timestampLocation(source, now)
	ts, err := time.ParseInLocation("2006-01-02 15:04:05", updatedAt, loc)
	switch {
	case err != nil:
		q.Quality, q.QualityReason = "invalid", "unparseable_timestamp"
	case ts.After(now.Add(cfg.futureSkew)):
		q.Quality, q.QualityReason = "invalid", "future_timestamp"
	}
}

// timestampLocation is the zone a source's bare UpdatedAt wall clock was
// written in: tgju and alanchand report Tehran time, bitpin and
// coinmarketcap report UTC, and every other source stamps time.Now() in
// the process's own location.
func timestampLocation(source string, now time.Time) *time.Location {
	switch source {
	case "tgju", "alanchand":
		return tehranLocation
	case "bitpin", "coinmarketcap":
		return time.UTC
	}
	return now.Location()
}

// parseQuoteTimestamp parses a quote's UpdatedAt in its source's zone.
// ok=false means missing or unparseable — never a guessed instant.
func parseQuoteTimestamp(source, updatedAt string, now time.Time) (time.Time, bool) {
	if updatedAt == "" {
		return time.Time{}, false
	}
	ts, err := time.ParseInLocation("2006-01-02 15:04:05", updatedAt, timestampLocation(source, now))
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

// assessJump compares q's price against prevPrice (0 means "no previous
// price on record" — a real stored price can never be exactly 0, see
// applyQuality's zero/negative drop, so this is unambiguous).
func assessJump(prevPrice float64, q *Quote, cfg qualityConfig) {
	if q.Quality != "" {
		return // an existing "invalid" (bad timestamp) is a stronger signal — don't downgrade it to "warning"
	}
	if prevPrice == 0 {
		return
	}
	change := math.Abs(q.Price-prevPrice) / prevPrice * 100
	if change > cfg.jumpPct {
		q.Quality, q.QualityReason = "warning", "jump_threshold_exceeded"
	}
}
