package currency

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"baseprog/internal/core"
)

// converter turns a price in one currency into another using this
// platform's own live data as the exchange-rate source — no separate FX
// provider needed. Every world currency this service tracks (USD, CNY,
// EUR, ...) is itself just a catalogued Symbol whose tgju source already
// IS "how many Toman is 1 unit of that currency" (tgju's own price_X
// convention, e.g. price_dollar_rl, price_cny, normalized Rial→Toman at
// ingestion — see tgju.go's normalizeRialToToman). IRT and IRR are
// fixed-ratio special cases (Toman = Rial ÷ 10); every other pair
// converts through IRT as a hub: amount_in_to = amount_in_from *
// rate(from→IRT) / rate(to→IRT).
//
// IRT, not IRR, is the hub deliberately: every Iranian-market price this
// service stores — tgju's gold/coins/FX-rates, Wallex/Tabdeal/Nobitex/
// Bitpin's crypto pairs — is meant to read as Toman, matching how
// Iranians actually quote prices day to day; IRR only shows up as a
// fixed-ratio target/source a caller can still explicitly ask for (e.g.
// {"currency":"IRR"}, or a country code whose ISO-4217 code is IRR).
//
// This is what makes a symbol's output currency a per-request choice
// instead of a fixed config value: "give me BTC in USD" and "give me BTC
// in CNY" both just pick a different target for the same conversion,
// live, using whatever this service's own sources currently say the
// exchange rate is — not a static multiplier someone has to keep
// updated by hand.
type converter struct {
	store     *Store
	symbols   symbolIndex
	providers providerIndex  // nil-safe: an empty/nil registry just means "priority" mode can't rank by enabled/health, only pick the first available value
	health    *healthTracker // nil-safe: see healthTracker.Snapshot/record's own nil-receiver guards
}

// rateToIRT returns how many Toman equal 1 unit of code. Deliberately
// does not recurse into convert/aggregate: every currency-rate symbol in
// the catalog has exactly one already-Toman-denominated tgju source
// (tgju's raw Rial value, normalized at ingestion — see tgju.go's
// normalizeRialToToman), so a direct average over just the Toman-native
// sources is both correct and guarantees this can never cycle back
// through convert().
func (c *converter) rateToIRT(ctx context.Context, code string) (float64, error) {
	rate, _, _, err := c.rateToIRTAt(ctx, code, 0, time.Now())
	return rate, err
}

// rateToIRTAt is rateToIRT plus the oldest received-at confirmation among
// the sources that actually contributed (0 = fixed-ratio, no live source
// involved; -1 = live source with unknown confirmation). With maxAge > 0 (money path,
// LAW-BASEPROG-CURRENCY-31) only fresh, valid sources contribute: a
// stale or invalid conversion rate must never silently price a payment.
func (c *converter) rateToIRTAt(ctx context.Context, code string, maxAge time.Duration, now time.Time) (float64, int64, bool, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	switch code {
	case "":
		// An unknown unit is never rate 1 and never assumed Toman
		// (B2-P1-02): the caller must skip or refuse it explicitly.
		return 0, 0, false, fmt.Errorf("%w: unknown currency unit (empty)", core.ErrBadRequest)
	case "IRT":
		return 1, 0, false, nil
	case "IRR":
		return 0.1, 0, false, nil // Rial = Toman ÷ 10, always — see this session's IRR/IRT correction
	}
	sym, ok := c.symbols.find(code)
	if !ok {
		return 0, 0, false, fmt.Errorf("%w: unknown currency %q (no matching symbol to derive an exchange rate from)", core.ErrBadRequest, code)
	}
	var sum float64
	var n int
	var oldestSeen int64
	unknownSeen := false
	degraded := false
	for _, src := range sym.Sources {
		q, ok, err := c.store.Get(ctx, src.Key)
		if err != nil {
			return 0, 0, false, err
		}
		if !ok {
			continue
		}
		currency := src.Currency
		if q.Currency != "" {
			currency = q.Currency // prefer the live-observed currency over the config's declared one
		}
		if currency != "IRT" {
			continue // only a genuinely Toman-denominated source can serve as a base exchange rate
		}
		if q.Quality == "invalid" {
			continue // invalid never prices anything, public or money (B2-P1-01)
		}
		if maxAge > 0 && (!quoteFreshForMoney(src.Source, q, maxAge, now) || !c.moneySourceOK(ctx, src.Source)) {
			continue
		}
		if !finiteQuote(q) {
			continue
		}
		if q.Quality != "" || !c.moneySourceOK(ctx, src.Source) {
			degraded = true // warning/unhealthy: labeled public, excluded on money above
		}
		sum += q.Price
		n++
		// Every contributing source's confirmation counts: one unknown
		// or implausibly future seen makes the conversion age unknown,
		// never the known age of the other sources.
		if q.ReceivedAt <= 0 || seenInFuture(q.ReceivedAt, now) {
			unknownSeen = true
		} else if oldestSeen == 0 || q.ReceivedAt < oldestSeen {
			oldestSeen = q.ReceivedAt
		}
	}
	if n == 0 {
		return 0, 0, false, fmt.Errorf("%w: no Toman-denominated rate data available yet for %q", core.ErrNotFound, code)
	}
	if unknownSeen || oldestSeen == 0 {
		oldestSeen = -1
	}
	return sum / float64(n), oldestSeen, degraded, nil
}

// seenInFuture reports a received-at marker implausibly ahead of now
// (beyond the same skew a quote timestamp gets). Such a marker is not
// "age zero": it is unknown age in public reads and fails closed on the
// money path.
func seenInFuture(seen int64, now time.Time) bool {
	return seen > now.Add(prioritySourceMaxAge).Unix()
}

// quoteFreshForMoney is the money-path gate for one quote
// (LAW-BASEPROG-CURRENCY-31/32): the source must have really confirmed
// this price within maxAge (ReceivedAt is never advanced by internal
// rewrites), the quote timestamp must exist, parse in its source's
// zone and not be implausibly future, the numbers must be finite, and
// quality must be clean — "invalid" and "warning" both fail closed on
// the money path until the owner decides otherwise (court decision 5).
// Anything unknown fails closed — never treated as fresh. The source
// timestamp's own age is not the gate: for poll sources it means "last
// changed", and a re-confirming poll is the real observation; what must
// never happen is that confirmation being faked internally.
func quoteFreshForMoney(source string, q Quote, maxAge time.Duration, now time.Time) bool {
	if q.Quality != "" || !finiteQuote(q) || q.ReceivedAt <= 0 || seenInFuture(q.ReceivedAt, now) {
		return false
	}
	if now.Sub(time.Unix(q.ReceivedAt, 0)) > maxAge {
		return false
	}
	ts, ok := parseQuoteTimestamp(source, q.UpdatedAt, now)
	if !ok || ts.After(now.Add(prioritySourceMaxAge)) {
		return false
	}
	return true
}

// moneySourceOK is the provider-state half of the money gate: a
// registry-tracked source that is disabled, stale, offline, or whose
// health cannot be read does not price money (fail closed, court
// decision 5 / B2-P1-01). An untracked source (a derived quote with no
// registry entry) is judged by its inherited confirmation age alone —
// that is exactly the age quoteFreshForMoney already checked.
func (c *converter) moneySourceOK(ctx context.Context, source string) bool {
	providerID := strings.ToLower(strings.TrimSpace(source))
	if c.providers == nil {
		return true
	}
	if _, tracked := c.providers.find(providerID); !tracked {
		return true
	}
	if !c.providers.isEnabled(providerID) {
		return false
	}
	if c.health == nil {
		return false // tracked but unverifiable: fail closed
	}
	snap, err := c.health.Snapshot(ctx, providerID)
	if err != nil {
		return false
	}
	switch c.health.Status(providerID, snap) {
	case "healthy", "degraded":
		return true
	}
	return false
}

// validateTargetCurrency reports whether code is a conversion target
// this service knows at all: the fixed-ratio IRT/IRR, or a catalogued
// symbol a rate can be derived from. Anything else is an invalid
// target — an explicit request error on every surface, even when the
// quote being converted has an unknown unit (B2-P1-02 round 2). A
// known target whose live rate data is merely unavailable yet is not
// invalid here; rateToIRT reports that separately.
func (c *converter) validateTargetCurrency(code string) error {
	code = strings.ToUpper(strings.TrimSpace(code))
	switch code {
	case "IRT", "IRR":
		return nil
	case "":
		return fmt.Errorf("%w: unknown currency unit (empty)", core.ErrBadRequest)
	}
	if _, ok := c.symbols.find(code); !ok {
		return fmt.Errorf("%w: unknown currency %q (no matching symbol to derive an exchange rate from)", core.ErrBadRequest, code)
	}
	return nil
}

// conversionFactor is the direct rate factor from one unit to
// another: rate(from->IRT) / rate(to->IRT). It is derived from the
// rates themselves, never from a converted price over the original
// price, so a zero or non-positive price cannot zero out the other
// monetary fields converted by the same factor (B2-P1-02 round 2).
func (c *converter) conversionFactor(ctx context.Context, from, to string) (float64, error) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" {
		return 0, fmt.Errorf("%w: unknown currency unit (empty)", core.ErrBadRequest)
	}
	if err := c.validateTargetCurrency(to); err != nil {
		return 0, err
	}
	if from == to {
		return 1, nil
	}
	fromRate, err := c.rateToIRT(ctx, from)
	if err != nil {
		return 0, err
	}
	toRate, err := c.rateToIRT(ctx, to)
	if err != nil {
		return 0, err
	}
	if toRate == 0 {
		return 0, fmt.Errorf("%w: no Toman-denominated rate data available yet for %q", core.ErrNotFound, to)
	}
	return fromRate / toRate, nil
}

// convert converts amount from currency "from" into "to" via the IRT
// hub. from=="" is treated as "already in to" — a no-op — since some
// tgju keys genuinely have no confidently-known unit (see
// currencyForKey's doc comment) and refusing to convert an unknown unit
// is safer than guessing one. Callers that must reject an invalid
// target even for an unknown-unit quote validate the target first
// (validateTargetCurrency, as convertQuote does).
func (c *converter) convert(ctx context.Context, amount float64, from, to string) (float64, error) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" || from == to {
		return amount, nil
	}
	factor, err := c.conversionFactor(ctx, from, to)
	if err != nil {
		return 0, err
	}
	return amount * factor, nil
}

// aggregateResult is one symbol's combined price in a chosen currency.
// Min/Max/Median/StdDev describe the spread across contributing sources
// (all already converted into Currency, so they're directly comparable)
// — additive multi-provider-divergence signals a caller can use without
// this service having to pick an outlier-rejection policy on their
// behalf.
type aggregateResult struct {
	Price      float64
	Currency   string
	SampleSize int
	UpdatedAt  string
	Min        float64
	Max        float64
	Median     float64
	StdDev     float64

	// AgeSeconds is the real age of the price: seconds since the oldest
	// received-at confirmation among contributing sources and conversion
	// rates (LAW-BASEPROG-CURRENCY-31). nil = unknown, never guessed.
	AgeSeconds *int64
	// Stale is AgeSeconds unknown or beyond the 5-minute money-path cap.
	Stale bool
	// EffectiveUpdatedAt is that oldest confirmation as RFC3339 UTC.
	EffectiveUpdatedAt string
	// Quality is "warning" when a contributing source or conversion
	// rate carried warning quality; empty means clean. Degraded is
	// true when the public result relied on warning quality, stale/
	// offline/disabled/unreadable health, or the priority fallback —
	// labeled, never silent, until owner decision 5 (B2-P1-01). The
	// money path never returns a degraded result: it fails closed.
	Quality  string
	Degraded bool
}

// sourceValue is one source's already-converted contribution to an
// aggregate — kept alongside the source name (not just a bare float) so
// "priority" mode can map a value back to which provider it came from.
type sourceValue struct {
	source    string
	value     float64
	updatedAt string // the quote's own timestamp, as the source reported it — see quoteAge for why it can't just be parsed as UTC
	seen      int64  // Unix second the source last confirmed this price (Quote.ReceivedAt); 0 = unknown
	// convSeen/convUnknown describe the conversion rate actually used
	// for THIS source's value, so the aggregate age can count only
	// contributing sources' conversion rates (B2-P1-08): a stale or
	// unknown-age rate behind a source that did not price the result
	// must not make the result look stale or unknown.
	convSeen     int64
	convUnknown  bool
	quality      string
	convDegraded bool
}

// prioritySourceMaxAge is how long a source may go without delivering
// data before "priority" skips past it to the next one. tgju polls every
// 60s, so this allows five missed cycles before failing over.
const prioritySourceMaxAge = 5 * time.Minute

// aggregate computes one symbol's combined price: every source's live
// quote is converted into targetCurrency first (see convert), so sources
// quoted in different native units never get silently averaged together
// — a source whose currency can't be converted (e.g. an unrelated
// currency code) is skipped rather than failing the whole request.
// Combines the converted values via the symbol's configured Aggregate
// (average/max/min/priority).
func (c *converter) aggregate(ctx context.Context, sym SymbolRecord, targetCurrency string) (aggregateResult, error) {
	return c.aggregateAt(ctx, sym, targetCurrency, 0, time.Now())
}

// aggregateAt is aggregate with an optional money-path freshness gate:
// maxAge > 0 excludes stale/invalid/unknown-age sources and conversion
// rates and fails closed when nothing fresh remains
// (LAW-BASEPROG-CURRENCY-31). maxAge == 0 keeps the public-read
// behaviour, with age and staleness reported instead of enforced.
func (c *converter) aggregateAt(ctx context.Context, sym SymbolRecord, targetCurrency string, maxAge time.Duration, now time.Time) (aggregateResult, error) {
	// Resolve the target's rate once, up front: an unknown/unresolvable
	// target currency is a request error (core.ErrBadRequest, via
	// rateToIRT) and must surface as one — it must never be swallowed
	// into a per-source skip and misreported as "no data yet" once every
	// source's conversion happens to fail for the same underlying reason.
	targetRate, targetSeen, targetDegraded, err := c.rateToIRTAt(ctx, targetCurrency, maxAge, now)
	if err != nil {
		return aggregateResult{}, err
	}

	var sourceValues []sourceValue
	for _, src := range sym.Sources {
		q, ok, err := c.store.Get(ctx, src.Key)
		if err != nil {
			return aggregateResult{}, err
		}
		if !ok || !finiteQuote(q) || q.Quality == "invalid" {
			continue // invalid never contributes (B2-P1-01)
		}
		if maxAge > 0 && (!quoteFreshForMoney(src.Source, q, maxAge, now) || !c.moneySourceOK(ctx, src.Source)) {
			continue
		}
		srcCurrency := src.Currency
		if q.Currency != "" {
			srcCurrency = q.Currency
		}
		fromRate, fromSeen, fromDegraded, err := c.rateToIRTAt(ctx, srcCurrency, maxAge, now)
		if err != nil {
			continue // this one source's own native currency isn't resolvable right now; the rest still count
		}
		value := q.Price * fromRate / targetRate
		if math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		sourceValues = append(sourceValues, sourceValue{
			source: src.Source, value: value, updatedAt: q.UpdatedAt, seen: q.ReceivedAt,
			convSeen: fromSeen, convUnknown: fromSeen < 0,
			quality: q.Quality, convDegraded: fromDegraded,
		})
	}
	if len(sourceValues) == 0 {
		if maxAge > 0 {
			return aggregateResult{}, fmt.Errorf("%w: no fresh data for symbol %q in %q within %s (stale, invalid or missing rate fails closed)", core.ErrNotFound, sym.Symbol, targetCurrency, maxAge)
		}
		return aggregateResult{}, fmt.Errorf("%w: no data yet for symbol %q in %q", core.ErrNotFound, sym.Symbol, targetCurrency)
	}

	values := make([]float64, len(sourceValues))
	for i, sv := range sourceValues {
		values[i] = sv.value
	}

	// contributing is who actually priced the result — the age and
	// updated_at describe them, not every source the symbol happens to
	// have. That is the gram fix: a fresh priority source next to an
	// hourly one is fresh, not as old as the hourly timestamp.
	var price float64
	var contributing []sourceValue
	priorityFallback := false
	switch sym.EffectiveAggregate() {
	case "max":
		price = maxOf(values)
		contributing = []sourceValue{sourceValues[argExtreme(values, true)]}
	case "min":
		price = minOf(values)
		contributing = []sourceValue{sourceValues[argExtreme(values, false)]}
	case "priority":
		chosen, fallback := c.pickPriority(ctx, sym, sourceValues)
		price = chosen.value
		contributing = []sourceValue{chosen}
		priorityFallback = fallback
	default: // "average"
		price = average(values)
		contributing = sourceValues
	}

	// Conversion age counts only rates that actually priced the result:
	// the target rate (always used) plus each contributing source's own
	// rate. SampleSize/Min/Max/Median/StdDev deliberately describe the
	// spread across ALL converted sources (a divergence signal), while
	// Price/age/updated_at describe the contributing ones.
	conversionSeen := targetSeen
	conversionUnknown := targetSeen < 0
	for _, sv := range contributing {
		if sv.convUnknown {
			conversionUnknown = true
		}
		if sv.convSeen > 0 && (conversionSeen <= 0 || sv.convSeen < conversionSeen) {
			conversionSeen = sv.convSeen
		}
	}

	min, max, med, dev := minOf(values), maxOf(values), median(values), stdDev(values)
	if isWholeNumberCurrency(targetCurrency) {
		price, min, max, med, dev = math.Round(price), math.Round(min), math.Round(max), math.Round(med), math.Round(dev)
	}

	quality := ""
	degraded := targetDegraded || priorityFallback
	for _, sv := range contributing {
		if sv.quality != "" {
			quality = sv.quality
			degraded = true
		}
		if sv.convDegraded || !c.moneySourceOK(ctx, sv.source) {
			degraded = true
		}
	}
	res := aggregateResult{
		Price: price, Currency: targetCurrency, SampleSize: len(values),
		Min: min, Max: max, Median: med, StdDev: dev, Stale: true,
		Quality: quality, Degraded: degraded,
	}
	// updated_at: the contributing source with the oldest confirmation;
	// ties keep list order. Without any confirmation, fall back to the
	// oldest non-empty timestamp string among contributors.
	oldestSeen := conversionSeen
	for _, sv := range contributing {
		if sv.seen > 0 && (oldestSeen == 0 || sv.seen < oldestSeen) {
			oldestSeen = sv.seen
		}
	}
	updatedAt := ""
	var updatedSeen int64
	for _, sv := range contributing {
		if sv.updatedAt == "" {
			continue
		}
		if updatedAt == "" || (sv.seen > 0 && (updatedSeen == 0 || sv.seen < updatedSeen)) {
			updatedAt, updatedSeen = sv.updatedAt, sv.seen
		}
	}
	res.UpdatedAt = updatedAt
	knownAge := oldestSeen > 0 && !conversionUnknown && !seenInFuture(oldestSeen, now) &&
		!(conversionSeen > 0 && seenInFuture(conversionSeen, now))
	for _, sv := range contributing {
		if sv.seen <= 0 || seenInFuture(sv.seen, now) {
			knownAge = false
		}
	}
	if knownAge {
		age := now.Unix() - oldestSeen
		if age < 0 {
			age = 0
		}
		res.AgeSeconds = &age
		res.Stale = time.Duration(age)*time.Second > prioritySourceMaxAge
		res.EffectiveUpdatedAt = time.Unix(oldestSeen, 0).UTC().Format(time.RFC3339)
	}
	return res, nil
}

func argExtreme(values []float64, wantMax bool) int {
	best := 0
	for i, v := range values {
		if (wantMax && v > values[best]) || (!wantMax && v < values[best]) {
			best = i
		}
	}
	return best
}

// isWholeNumberCurrency reports whether code is conventionally always
// quoted as a whole number — Toman and Rial prices are never fractional
// in everyday Iranian market use, unlike a USD-denominated crypto price
// (e.g. "67543.21"), which genuinely needs decimals. Averaging several
// whole-number sources together (or dividing by a peg rate like 0.9997
// — see usdt_peg_agent.go) can still produce a long fractional result
// even when every input was a clean integer; this rounds that back to
// the convention the target currency actually uses, rather than
// surfacing a technically-precise but never-otherwise-seen decimal.
func isWholeNumberCurrency(code string) bool {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "IRT", "IRR":
		return true
	default:
		return false
	}
}

// pickPriority walks sym.Sources in their existing YAML order — that
// list order IS the priority order, deliberately not a second explicit
// priority field that could drift out of sync with it — and returns the
// first available value whose provider is both enabled and currently
// healthy or degraded. If none qualify (registry/health data hasn't
// loaded, or every provider is stale/offline right now), falls back to
// the first available value at all, matching every other aggregate
// mode's existing behavior — a full health outage degrades to "still
// answer with what we have" rather than turning a working lookup into a
// 404 the other three modes wouldn't have produced either.
func (c *converter) pickPriority(ctx context.Context, sym SymbolRecord, sourceValues []sourceValue) (sourceValue, bool) {
	byName := make(map[string]sourceValue, len(sourceValues))
	for _, sv := range sourceValues {
		byName[sv.source] = sv
	}
	now := time.Now()
	for _, src := range sym.Sources {
		sv, ok := byName[src.Source]
		if !ok {
			continue
		}
		v := sv
		// Normalized the same way providerIndex.find/isEnabled already
		// do internally — health.Snapshot builds its Redis key directly
		// from this string with no normalization of its own, so a
		// differently-cased SourceRef.Source (isEnabled would still
		// match, since it normalizes) must not silently miss the health
		// hash the agent actually wrote under a lowercase id.
		providerID := strings.ToLower(strings.TrimSpace(src.Source))
		if p, tracked := c.providers.find(providerID); tracked && !p.Enabled {
			continue // registered but disabled; untracked derived sources are judged below
		}
		// Two kinds of source, two different staleness signals.
		//
		// A registry-tracked provider is judged by provider health, which
		// already means "is it still delivering" and already fails a
		// source over after its own interval × CURRENCY_HEALTH_STALE_
		// MULTIPLIER (three missed 60s polls, for tgju). Its quote
		// timestamp must NOT be used here: tgju's timestamp is when the
		// price last *changed*, so a dollar sitting still in a quiet
		// market — verified live, "fetched 963 quotes (0 changed)" every
		// 60s while that timestamp stayed put — would look exactly like a
		// dead feed and hand the answer to the fallbacks.
		//
		// A derived source (usdt_peg_agent's *-usdt-adjust keys) has no
		// registry entry and records no health at all, so deriveStatus
		// would call it "offline" forever while it publishes perfectly
		// good prices — discarding every fallback and leaving only the
		// failed first source. For those the quote's own timestamp IS the
		// right signal: it genuinely means "when we computed this", and is
		// restamped on every underlying tick.
		_, tracked := c.providers.find(providerID)
		if !tracked {
			// Unknown age is not fresh: a derived source whose
			// timestamp cannot be read is not preferred over a known
			// one (it remains the last-resort fallback below).
			if age, known := quoteAge(src.Source, sv.updatedAt, now); !known || age > prioritySourceMaxAge {
				continue
			}
			return v, false
		}
		if c.health != nil {
			snap, err := c.health.Snapshot(ctx, providerID)
			if err != nil {
				continue // health unreadable is not health proven
			}
			switch c.health.Status(providerID, snap) {
			case "healthy", "degraded":
				return v, false
			default:
				continue
			}
		}
		return v, false
	}
	return sourceValues[0], true // public fallback, labeled degraded; money never reaches here
}

// quoteAge returns how old a quote's own timestamp is, and whether it
// could be determined at all. known=false (never a zero age) means the
// timestamp was missing or unparseable — the caller must then not treat
// the source as stale, since "we can't tell" is not "it's old".
//
// The zone comes from the same rule quality.go's assessTimestamp already
// relies on, and it is not optional: UpdatedAt is a bare wall-clock
// string with no offset, and sources disagree about which wall clock it
// is. tgju reports Tehran time, everything else stamps time.Now() in the
// process's own zone. Parsing tgju's string as UTC would make a fresh
// quote look 3.5 hours in the future — which, for a staleness check,
// silently reads as "perfectly fresh" and defeats the whole point.
func quoteAge(source, updatedAt string, now time.Time) (time.Duration, bool) {
	if updatedAt == "" {
		return 0, false
	}
	ts, ok := parseQuoteTimestamp(strings.ToLower(strings.TrimSpace(source)), updatedAt, now)
	if !ok {
		return 0, false
	}
	return now.Sub(ts), true
}

func maxOf(values []float64) float64 {
	m := values[0]
	for _, v := range values[1:] {
		if v > m {
			m = v
		}
	}
	return m
}

func minOf(values []float64) float64 {
	m := values[0]
	for _, v := range values[1:] {
		if v < m {
			m = v
		}
	}
	return m
}

func average(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// median returns the middle value (or the average of the two middle
// values for an even count) of a copy of values, sorted ascending.
func median(values []float64) float64 {
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}

// stdDev returns the population standard deviation (divide by N, not
// N-1) of values — this describes the spread across whatever sources
// this symbol actually has right now (a full population, not a sample
// drawn from a larger one), and 0 for fewer than 2 values rather than
// an undefined/NaN result.
func stdDev(values []float64) float64 {
	if len(values) < 2 {
		return 0
	}
	mean := average(values)
	var sumSq float64
	for _, v := range values {
		d := v - mean
		sumSq += d * d
	}
	return math.Sqrt(sumSq / float64(len(values)))
}
