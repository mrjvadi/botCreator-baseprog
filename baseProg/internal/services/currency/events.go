package currency

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"sort"
	"strconv"
	"sync/atomic"
	"time"
)

// events.go defines this service's NATS events and, above all, which
// audience each one is for. The versioned envelope (event id, schema
// version, timestamp) follows this domain's Data Hub convention
// (<noun>.<verb>.v1); the raw map[string]Quote payload is the older,
// internal shape this service's own agents still consume.

const eventSchemaVersion = 1

// NATS subjects, split by audience — the same split core.Endpoint.Internal
// draws for request/reply.
//
// The two raw subjects carry map[string]Quote keyed by raw provider keys,
// and those keys are provider-prefixed (wallex_btctmn, coinmarketcap_
// bitcoin, ...) — so merely reading one tells you which upstreams this
// platform buys from. They exist for this service's own agents
// (symbol-change-notifier, usdt-peg-adjuster) and the admin dashboard,
// which is why they live under internal.* rather than in the consumer
// namespace.
//
// subjectSymbolPriceChangedV1 is the consumer-facing one: canonical
// symbols, no provider identity anywhere in it.
const (
	subjectRawUpdated = "internal.currency.raw.updated"
	subjectRawQuoteV1 = "internal.currency.raw.quote.updated.v1"

	subjectSymbolPriceChangedV1 = "currency.symbol.price_changed.v1"
)

// newEventID returns a random correlation id for one event envelope —
// same crypto/rand-based approach as translation's newRequestID
// (internal/services/translation/model.go), not a new uuid dependency.
func newEventID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "evt-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

// quoteUpdatedV1 is subjectRawQuoteV1's payload: the same changed-quotes
// map subjectRawUpdated carries, wrapped in an envelope giving an event
// id and a schema version to code against.
//
// Internal (see the subject constants): its map keys are raw
// provider-prefixed keys. It also carries no source/provider field —
// stripped when provider identity was pulled out of every payload — but
// the keys alone are why this stays off the consumer namespace.
type quoteUpdatedV1 struct {
	EventID       string           `json:"event_id"`
	SchemaVersion int              `json:"schema_version"`
	OccurredAt    time.Time        `json:"occurred_at"`
	Quotes        map[string]Quote `json:"quotes"`
}

// providerStatusChangedV1 is currency.provider.status_changed.v1's
// payload — published only on an actual status transition (see
// health.go's record()), so consumers only see a message when there's
// something to react to, not a heartbeat on every check.
type providerStatusChangedV1 struct {
	Provider string `json:"provider"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// maxQuotesPerPublish bounds one raw-updated message. An all-market
// batch can change thousands of keys at once; one giant message blows
// past NATS max payload and the whole batch is lost (B2-P1-13), so
// changed quotes publish in bounded chunks and every failure is logged
// with its subject instead of vanishing.
const maxQuotesPerPublish = 200

func chunkQuotes(changed map[string]Quote) []map[string]Quote {
	if len(changed) == 0 {
		return nil
	}
	keys := make([]string, 0, len(changed))
	for k := range changed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var chunks []map[string]Quote
	for start := 0; start < len(keys); start += maxQuotesPerPublish {
		end := start + maxQuotesPerPublish
		if end > len(keys) {
			end = len(keys)
		}
		chunk := make(map[string]Quote, end-start)
		for _, k := range keys[start:end] {
			chunk[k] = changed[k]
		}
		chunks = append(chunks, chunk)
	}
	return chunks
}

// publishChanged publishes changed on the internal raw subject in
// bounded chunks, logging (never swallowing) marshal/publish failures.
// publishFailures counts failed publishes so a lost event is
// observable, never silent (B2-P1-13).
var publishFailures atomic.Int64

func publishChanged(publish Publisher, changed map[string]Quote) {
	if publish == nil || len(changed) == 0 {
		return
	}
	for _, chunk := range chunkQuotes(changed) {
		data, err := json.Marshal(chunk)
		if err != nil {
			log.Printf("currency: publish %s: marshal %d quotes: %v", subjectRawUpdated, len(chunk), err)
			continue
		}
		if err := publish(subjectRawUpdated, data); err != nil {
			publishFailures.Add(1)
			log.Printf("currency: publish %s (%d quotes): %v", subjectRawUpdated, len(chunk), err)
		}
	}
}

// publishQuoteUpdatedV1 wraps changed and publishes it to
// subjectRawQuoteV1 in the same bounded chunks, alongside (never
// instead of) the caller's subjectRawUpdated publish.
func publishQuoteUpdatedV1(publish Publisher, changed map[string]Quote) {
	if publish == nil || len(changed) == 0 {
		return
	}
	for _, chunk := range chunkQuotes(changed) {
		data, err := json.Marshal(quoteUpdatedV1{
			EventID:       newEventID(),
			SchemaVersion: eventSchemaVersion,
			OccurredAt:    time.Now().UTC(),
			Quotes:        chunk,
		})
		if err != nil {
			log.Printf("currency: publish %s: marshal %d quotes: %v", subjectRawQuoteV1, len(chunk), err)
			continue
		}
		if err := publish(subjectRawQuoteV1, data); err != nil {
			publishFailures.Add(1)
			log.Printf("currency: publish %s (%d quotes): %v", subjectRawQuoteV1, len(chunk), err)
		}
	}
}

// symbolPriceChangedV1 is currency.symbol.price_changed.v1's payload —
// see symbol_change_agent.go. Deliberately carries no source attribution
// (a subscriber learns "bitcoin moved to X", never which raw source
// moved it) and is only ever published when Price differs from
// PreviousPrice — an unchanged aggregate, or a symbol observed for the
// first time with nothing yet to compare against, produces no event.
type symbolPriceChangedV1 struct {
	EventID       string    `json:"event_id"`
	SchemaVersion int       `json:"schema_version"`
	OccurredAt    time.Time `json:"occurred_at"`
	Symbol        string    `json:"symbol"`
	Label         string    `json:"label"`
	Price         float64   `json:"price"`
	PreviousPrice float64   `json:"previous_price"`
	Currency      string    `json:"currency"`
	Direction     string    `json:"direction"` // "up" | "down" — never equal, see the doc comment above
	UpdatedAt     string    `json:"updated_at"`
	// Age/Stale/Quality/Degraded carry the aggregate's real age and
	// quality label (B2-P1-03): a subscriber must never have to treat
	// an event price as fresh by default.
	AgeSeconds         *int64 `json:"age_seconds"`
	Stale              bool   `json:"stale"`
	EffectiveUpdatedAt string `json:"effective_updated_at,omitempty"`
	Quality            string `json:"quality,omitempty"`
	Degraded           bool   `json:"degraded,omitempty"`
	// DailyMin/DailyMax are this symbol's lowest/highest recorded price
	// over the last 24h (see Store.DailyRange) — omitted entirely (not
	// zero) when history is unavailable or this symbol has no recorded
	// point yet in that window, never guessed as 0.
	DailyMin float64 `json:"daily_min,omitempty"`
	DailyMax float64 `json:"daily_max,omitempty"`
	// History is this symbol's last 7 days as OHLC candles, 7 per day
	// (49 total, oldest first) — enough for a subscriber to draw a week's
	// trend straight from the event without a follow-up query. Same
	// source as DailyMin/DailyMax (the canonical symbol's own recorded
	// points). Candles with no recorded price in them are omitted rather
	// than padded, so early on — or after an outage — the array is simply
	// shorter; it's omitted entirely when history is unavailable.
	History []Candle `json:"history,omitempty"`
}

// The event's history window, fixed rather than configurable: every
// subscriber gets the same shape, so none has to negotiate one.
const (
	eventHistoryDays          = 7
	eventHistoryCandlesPerDay = 7
)

// publishSymbolPriceChangedV1 wraps sym's newly computed price into an
// envelope and publishes it — same "nil publish is a no-op, marshal
// errors are swallowed rather than breaking ingestion" pattern as
// publishQuoteUpdatedV1. dailyMin/dailyMax are only included if
// haveDailyRange is true (see Store.DailyRange's own ok return); history
// is only included if non-empty.
func publishSymbolPriceChangedV1(publish Publisher, sym SymbolRecord, res aggregateResult, prevPrice float64, direction string, dailyMin, dailyMax float64, haveDailyRange bool, history []Candle) error {
	if publish == nil {
		return nil
	}
	evt := symbolPriceChangedV1{
		EventID:            newEventID(),
		SchemaVersion:      eventSchemaVersion,
		OccurredAt:         time.Now().UTC(),
		Symbol:             sym.Symbol,
		Label:              sym.PrimaryLabel("fa"),
		Price:              res.Price,
		PreviousPrice:      prevPrice,
		Currency:           res.Currency,
		Direction:          direction,
		UpdatedAt:          res.UpdatedAt,
		AgeSeconds:         res.AgeSeconds,
		Stale:              res.Stale,
		EffectiveUpdatedAt: res.EffectiveUpdatedAt,
		Quality:            res.Quality,
		Degraded:           res.Degraded,
		History:            history,
	}
	if haveDailyRange {
		evt.DailyMin, evt.DailyMax = dailyMin, dailyMax
	}
	data, err := json.Marshal(evt)
	if err != nil {
		return err
	}
	if err := publish(subjectSymbolPriceChangedV1, data); err != nil {
		publishFailures.Add(1)
		log.Printf("currency: publish %s: %v", subjectSymbolPriceChangedV1, err)
		return err
	}
	return nil
}

// marshalEventV1 is the shared envelope-marshal step for events that
// don't carry a Quotes map (e.g. provider health) — id/version/timestamp
// are handled here so each event type only defines its own payload
// fields.
func marshalEventV1(source string, payload providerStatusChangedV1) ([]byte, error) {
	return json.Marshal(struct {
		EventID       string    `json:"event_id"`
		SchemaVersion int       `json:"schema_version"`
		Source        string    `json:"source"`
		OccurredAt    time.Time `json:"occurred_at"`
		providerStatusChangedV1
	}{
		EventID:                 newEventID(),
		SchemaVersion:           eventSchemaVersion,
		Source:                  source,
		OccurredAt:              time.Now().UTC(),
		providerStatusChangedV1: payload,
	})
}
