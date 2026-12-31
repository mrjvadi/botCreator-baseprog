// Package chart renders price charts as PNG images and hosts them on this
// platform's CDN, so any consumer (MarketRateBot's inline results, and now
// a second service that needs the same pictures) gets a permanent image
// URL instead of each one growing its own rasterizer, its own cache and
// its own upload path.
//
// Three things make it more than a "render on request" helper:
//
//   - A short cache (Config.CacheTTL, 15s by default). Prices move
//     constantly but nobody needs a per-request rasterize; within the TTL
//     the same URL is handed straight back.
//
//   - A hot set. Every get counts as a hit, and the refresher agent
//     (agent.go) keeps the most-requested symbols re-rendered in the
//     background, so the charts people actually ask for are already warm
//     by the time they're asked for. A refresh whose price hasn't moved
//     re-stamps the cache instead of rasterizing — see renderer.render.
//
//   - Priority. A request for a chart that isn't cached jumps ahead of
//     every background refresh in the queue (worker.go) and the caller
//     waits for that one render, rather than queueing behind twenty
//     warm-ups it doesn't care about.
//
// Prices are this service's own business: it subscribes to
// currency.symbol.price_changed.v1 and falls back to querying the currency
// service directly (prices.go). Callers pass a symbol, never a price.
package chart

import "time"

// Candle mirrors the currency service's OHLC shape — the history carried
// by currency.symbol.price_changed.v1 and returned by svc.v1.currency.history.
// Redeclared rather than imported: no service in this platform imports
// another's package, they share wire formats instead (see ARCHITECTURE.md).
type Candle struct {
	Time  time.Time `json:"time"`
	Open  float64   `json:"open"`
	High  float64   `json:"high"`
	Low   float64   `json:"low"`
	Close float64   `json:"close"`
}

// Quote is everything the renderer needs about one symbol: the current
// number, what it was before, and enough history to draw a line. Assembled
// by the price feed (prices.go) from whichever source answered.
type Quote struct {
	Symbol        string    `json:"symbol"`
	Label         string    `json:"label"`
	Price         float64   `json:"price"`
	PreviousPrice float64   `json:"previous_price"`
	Currency      string    `json:"currency"`
	UpdatedAt     time.Time `json:"updated_at"`
	// AgeSeconds/Stale are currency's own real freshness verdict
	// (effective_updated_at/age_seconds/stale on the wire), never
	// derived from the zone-less updated_at wall clock. nil age =
	// unknown, which is stale, never a guessed fresh.
	AgeSeconds *int64   `json:"age_seconds,omitempty"`
	Stale      bool     `json:"stale,omitempty"`
	History    []Candle `json:"history,omitempty"`
}

// Image is one rendered chart as it currently lives on the CDN. FileID is
// kept alongside URL specifically so the *next* render of this symbol can
// delete this file (see renderer.publish) — without it a refreshed chart
// would leave its predecessor behind forever.
type Image struct {
	URL        string    `json:"url"`
	FileID     string    `json:"file_id"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	Bytes      int       `json:"bytes"`
	Price      float64   `json:"price"`
	Currency   string    `json:"currency"`
	RenderedAt time.Time `json:"rendered_at"`
	// Owner is the cdn file owner: platform for the default/hot
	// variant, the requesting credential owner for a custom one.
	Owner string `json:"-"`
	// PriceAt is when the drawn price was observed; Stale marks a
	// price older than the freshness cap, never restamped as fresh.
	PriceAt time.Time `json:"price_at,omitempty"`
	Stale   bool      `json:"stale,omitempty"`
}

// Valid reports whether this is a real rendered image rather than the
// zero value of a cache entry that has never been rendered.
func (i Image) Valid() bool { return i.URL != "" }

// pendingDelete is one superseded file waiting out its grace period before
// being removed from the CDN (see Service.retire).
type pendingDelete struct {
	img      Image
	due      time.Time
	attempts int
}
