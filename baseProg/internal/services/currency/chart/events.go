package chart

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"
)

// subjectImageUpdatedV1 is this service's only event, published every time
// a symbol's chart is actually replaced — never on a cache re-stamp, so
// receiving one always means the picture at that URL is new.
//
// It carries the price it was drawn from, not just the link: a consumer
// that wants to show the chart almost always wants to print the number
// next to it, and making it re-query for a price it would only be
// re-deriving from the same render is pure round trips. The naming follows
// this domain's <noun>.<verb>.v1 convention (currency.symbol.price_changed.v1).
const subjectImageUpdatedV1 = "chart.image.updated.v1"

const eventSchemaVersion = 1

type imageUpdatedV1 struct {
	EventID       string    `json:"event_id"`
	SchemaVersion int       `json:"schema_version"`
	OccurredAt    time.Time `json:"occurred_at"`

	Symbol string `json:"symbol"`
	Label  string `json:"label,omitempty"`

	URL    string `json:"url"`
	FileID string `json:"file_id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`

	Price         float64 `json:"price"`
	PreviousPrice float64 `json:"previous_price,omitempty"`
	Currency      string  `json:"currency,omitempty"`

	// ReplacedFileID is the CDN id this render superseded, reported so a
	// consumer holding the old link knows it is about to stop resolving
	// (the file is deleted right after this event unless
	// chart.retain_on_replace is set). Empty on a symbol's first render.
	ReplacedFileID string `json:"replaced_file_id,omitempty"`

	// Variant is always the default variant: custom renders never
	// publish this event. PriceAt/Stale carry price freshness.
	Variant struct {
		Currency string `json:"currency,omitempty"`
		Lang     string `json:"lang,omitempty"`
		Default  bool   `json:"default"`
	} `json:"variant"`
	PriceAt time.Time `json:"price_at,omitempty"`
	Stale   bool      `json:"stale"`
}

// newEventID returns a correlation id for one envelope — the same
// crypto/rand approach the currency service uses, not a new dependency.
func newEventID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "evt-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

// publishImageUpdated announces one finished render. A nil publisher (no
// NATS in this process) and a marshal failure are both silent no-ops:
// producing the image is this service's job, and announcing it must never
// be able to fail that job.
func (s *Service) publishImageUpdated(q Quote, img, previous Image, v variant) {
	if s.publish == nil {
		return
	}
	ev := imageUpdatedV1{
		EventID:        newEventID(),
		SchemaVersion:  eventSchemaVersion,
		OccurredAt:     time.Now().UTC(),
		Symbol:         q.Symbol,
		Label:          q.Label,
		URL:            img.URL,
		FileID:         img.FileID,
		Width:          img.Width,
		Height:         img.Height,
		Price:          img.Price,
		PreviousPrice:  q.PreviousPrice,
		Currency:       img.Currency,
		ReplacedFileID: previous.FileID,
		PriceAt:        img.PriceAt,
		Stale:          img.Stale,
	}
	ev.Variant.Currency = v.currency
	ev.Variant.Lang = v.lang
	ev.Variant.Default = true
	data, err := json.Marshal(ev)
	if err != nil {
		return
	}
	s.publish(subjectImageUpdatedV1, data)
}
