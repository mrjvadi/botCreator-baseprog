package chart

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/traffic"
)

// FileSaver and FileDeleter are how this service reaches the CDN. Function
// types injected by main.go, exactly like Publish/Subscribe — no service
// in this platform imports another's package, and a chart that wrote files
// itself would be the second copy of storage this family already decided
// to have only one of.
//
// A nil FileSaver leaves the service running but unable to produce a URL,
// which every render then reports as its error; a nil FileDeleter simply
// means replaced images are left behind.
// FileSaver/FileDeleter carry the file owner explicitly: the cdn
// contract checks ownership on save quota and on delete, so chart
// can only delete its own files (INTERNAL-08).
type (
	FileSaver   func(data []byte, filename, contentType, owner string) (id, url string, err error)
	FileDeleter func(id, owner string) error
)

// Config combines this service's typed settings (loaded centrally — see
// internal/platform/config) with the runtime handles main.go builds once.
type Config struct {
	platformconfig.ChartConfig

	Publish    Publisher
	Subscribe  Subscriber
	Request    Requester
	SaveFile   FileSaver
	DeleteFile FileDeleter
	// Traffic records icon-download and warm-upload legs in the
	// platform bucket; nil disables recording (tests).
	Traffic *traffic.Recorder
}

// priorityQueueDepth is how many on-demand renders can be waiting before
// dispatch starts running them inline. Deep enough that a normal burst
// queues in order behind the pool, shallow enough that a pathological one
// doesn't build a minutes-long backlog of work whose callers have all
// timed out by the time it runs.
const priorityQueueDepth = 128

type Service struct {
	cfg   platformconfig.ChartConfig
	reg   *registry
	feed  *priceFeed
	icons *iconStore
	warm  *warmer

	priority   chan job
	background chan job

	publish    Publisher
	saveFile   FileSaver
	deleteFile FileDeleter
	traffic    *traffic.Recorder

	// rasterize is the shell-out to resvg, held as a field so tests can
	// replace it and never need the binary installed.
	rasterize func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error)

	// pending holds files that have been superseded but are still being
	// served, so a consumer holding a link it was just given can still
	// fetch it. Swept by sweepRetired; see retire for why deletion is not
	// immediate.
	pendingMu sync.Mutex
	pending   []pendingDelete

	unsubscribe func()
	stopWorkers func()
}

func New(cfg Config) *Service {
	c := withFallbacks(cfg.ChartConfig)
	if err := validateChartConfig(c); err != nil {
		panic(err.Error())
	}
	s := &Service{
		cfg:        c,
		reg:        newRegistry(),
		feed:       newPriceFeed(cfg.Request, c.Timeout),
		icons:      newIconStore(c.IconsPath, c.Timeout),
		warm:       newWarmer(c.WarmAPIBaseURL, os.Getenv(c.WarmBotTokenEnv), c.WarmChatID, c.Timeout),
		priority:   make(chan job, priorityQueueDepth),
		background: make(chan job, max(c.HotSetSize, 1)),
		publish:    cfg.Publish,
		saveFile:   cfg.SaveFile,
		deleteFile: cfg.DeleteFile,
		traffic:    cfg.Traffic,
		rasterize:  runResvg(c.ResvgPath),
	}

	// Both of these are started here rather than from an agent, because
	// both are needed on a process that runs no agents at all: an API-only
	// role still has to answer chart requests, and answering one means
	// having a price for it and a worker to render it. The pool's context
	// is rooted at Background and cancelled by Close, which in the server
	// means "when the process ends" — its jobs are individually bounded by
	// RenderTimeout, so there is nothing to drain.
	s.icons.traffic = cfg.Traffic
	if s.warm != nil {
		s.warm.traffic = cfg.Traffic
	}
	unsub, err := s.feed.subscribe(cfg.Subscribe)
	if err != nil {
		log.Printf("chart: price subscription unavailable (%v) — falling back to direct queries", err)
	}
	s.unsubscribe = unsub

	ctx, cancel := context.WithCancel(context.Background())
	s.stopWorkers = cancel
	s.startWorkers(ctx)
	// Idle eviction and delete sweeping run even when the hot-set
	// refresher is disabled (HotSetSize=0).
	go s.evictLoop(ctx)

	return s
}

func (s *Service) evictLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			for _, dead := range s.reg.evictIdle(idleRetention, now) {
				s.retire(dead)
			}
			s.sweepRetired(now)
		}
	}
}

// validateChartConfig caps config so a hand-edited YAML cannot
// allocate unbounded workers, pixels or queues; over-cap is a loud
// startup failure, never a silent clamp.
func validateChartConfig(c platformconfig.ChartConfig) error {
	switch {
	case c.Workers > 8:
		return fmt.Errorf("chart: workers %d exceeds cap 8", c.Workers)
	case c.Width > 2048 || c.Height > 2048:
		return fmt.Errorf("chart: dimensions %dx%d exceed cap 2048", c.Width, c.Height)
	case c.HotSetSize > 200:
		return fmt.Errorf("chart: hot_set_size %d exceeds cap 200", c.HotSetSize)
	case c.RenderTimeout > 2*time.Minute:
		return fmt.Errorf("chart: render_timeout %s exceeds cap 2m", c.RenderTimeout)
	case c.Timeout > 2*time.Minute:
		return fmt.Errorf("chart: timeout %s exceeds cap 2m", c.Timeout)
	case c.CacheTTL > time.Hour:
		return fmt.Errorf("chart: cache_ttl %s exceeds cap 1h", c.CacheTTL)
	}
	return nil
}

// validateVariant bounds every caller-controlled variant field.
func validateVariant(v variant) error {
	if len(v.symbol) > 64 {
		return fmt.Errorf("%w: symbol too long", core.ErrBadRequest)
	}
	for _, r := range v.symbol {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return fmt.Errorf("%w: invalid symbol", core.ErrBadRequest)
		}
	}
	if len(v.currency) > 8 {
		return fmt.Errorf("%w: currency too long", core.ErrBadRequest)
	}
	for _, r := range v.currency {
		if r < 'A' || r > 'Z' {
			return fmt.Errorf("%w: invalid currency", core.ErrBadRequest)
		}
	}
	if v.lang != "" && v.lang != "fa" && v.lang != "en" {
		return fmt.Errorf("%w: unsupported lang", core.ErrBadRequest)
	}
	if utf8.RuneCountInString(v.title) > 80 {
		return fmt.Errorf("%w: title too long", core.ErrBadRequest)
	}
	for _, r := range v.title {
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: invalid title", core.ErrBadRequest)
		}
	}
	return nil
}

// withFallbacks guards against a config that would make the service
// silently useless — a zero worker count or a zero-size image. Defaults
// come from internal/platform/config; these are the floor under a
// hand-edited YAML, not a second copy of the defaults.
func withFallbacks(c platformconfig.ChartConfig) platformconfig.ChartConfig {
	if c.Workers < 1 {
		c.Workers = 1
	}
	if c.Width < 1 {
		c.Width = 800
	}
	if c.Height < 1 {
		c.Height = 450
	}
	if c.CacheTTL <= 0 {
		c.CacheTTL = 15 * time.Second
	}
	if c.RefreshInterval <= 0 {
		c.RefreshInterval = 15 * time.Second
	}
	if c.RenderTimeout <= 0 {
		c.RenderTimeout = 20 * time.Second
	}
	if c.Timeout <= 0 {
		c.Timeout = 30 * time.Second
	}
	if c.ResvgPath == "" {
		c.ResvgPath = "resvg"
	}
	return c
}

// Name is the sub-identity inside currency; chart is not a
// separately registered service (court C7).
// Enabled reports the configured enabled flag; currency attaches
// chart endpoints/agents only when true (checkpoint 92 A-1).
func (s *Service) Enabled() bool { return s.cfg.Enabled }

func (s *Service) Name() string    { return "chart" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent {
	if s.cfg.HotSetSize <= 0 {
		return nil // warm-up explicitly disabled: render purely on demand
	}
	return []core.Agent{&refreshAgent{svc: s}}
}

// Close releases the price subscription and stops the render pool.
// main.go never needs it — the process exiting does the same thing — but
// a caller that builds a Service and discards it, a test above all, would
// otherwise leak a subscription and Workers goroutines.
func (s *Service) Close() {
	if s.unsubscribe != nil {
		s.unsubscribe()
	}
	if s.stopWorkers != nil {
		s.stopWorkers()
	}
}

func (s *Service) Endpoints() []core.Endpoint {
	// Endpoints are appended to currency's surface:
	// svc.v1.currency.chart plus internal chart-stats/invalidate.
	return []core.Endpoint{
		{Name: "chart", Handler: s.get},
		{Name: "chart-stats", Handler: s.stats, Internal: true},
		{Name: "chart-invalidate", Handler: s.invalidate, Internal: true, Write: true},
	}
}

// getResponse is what a caller gets back: the link, and the price the
// picture was drawn from so it can print the two together without a
// second call.
type getResponse struct {
	Symbol     string    `json:"symbol"`
	URL        string    `json:"url"`
	FileID     string    `json:"file_id"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	Price      float64   `json:"price"`
	Currency   string    `json:"currency,omitempty"`
	RenderedAt time.Time `json:"rendered_at"`
	Cached     bool      `json:"cached"`
	// Price freshness is explicit: a stale price is labelled, with
	// its age, never restamped as fresh (CHART-02).
	PriceAt         time.Time `json:"price_at,omitempty"`
	PriceAgeSeconds *int64    `json:"price_age_seconds,omitempty"`
	Stale           bool      `json:"stale"`
	Variant         struct {
		Currency string `json:"currency,omitempty"`
		Lang     string `json:"lang,omitempty"`
		Default  bool   `json:"default"`
	} `json:"variant"`
}

// get returns a chart image URL for one symbol, rendering it first if
// there isn't a fresh one. Request: {"symbol": "usd"}.
//
// This is the priority path: a cold symbol here jumps the whole background
// refresh queue and the call returns as soon as that one render is done,
// rather than after whatever warm-up work happened to be queued.
func (s *Service) get(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol string `json:"symbol"`
		// Currency and Lang pick which rendering of the card to serve.
		// Both empty is the card this service has always produced: the
		// symbol's own currency, labelled in Persian.
		Currency string `json:"currency"`
		Lang     string `json:"lang"`
		// Title, when given, replaces the catalog-derived label outright
		// — see variant.title and prices.go's fetch.
		Title string `json:"title"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	v := variant{
		symbol:   body.Symbol,
		currency: strings.ToUpper(strings.TrimSpace(body.Currency)),
		lang:     strings.ToLower(strings.TrimSpace(body.Lang)),
		title:    strings.TrimSpace(body.Title),
	}
	// Persian is what the default card is already labelled in, so asking
	// for it by name is asking for the default. Without this, every
	// Persian reader — nearly all of them — would key a second cache
	// entry holding the same picture as the one being kept warm.
	if v.lang == defaultCardLang {
		v.lang = ""
	}
	v.symbol = normalizeSymbol(v.symbol)
	if err := validateVariant(v); err != nil {
		return nil, err
	}
	if !v.isDefault() {
		owner, _ := traffic.OwnerFromContext(ctx)
		v.owner = owner
	}
	img, cached, err := s.image(ctx, v)
	if err != nil {
		return nil, err
	}
	resp := getResponse{
		Symbol:     normalizeSymbol(body.Symbol),
		URL:        img.URL,
		FileID:     img.FileID,
		Width:      img.Width,
		Height:     img.Height,
		Price:      img.Price,
		Currency:   img.Currency,
		RenderedAt: img.RenderedAt,
		Cached:     cached,
		PriceAt:    img.PriceAt,
		Stale:      img.Stale || priceStale(img.PriceAt, time.Now()),
	}
	// Age is present whenever price_at is a real past instant
	// (including 0 for a just-confirmed price); a future or
	// unknown price_at is stale and carries no invented age.
	if !img.PriceAt.IsZero() && !img.PriceAt.After(time.Now()) {
		age := int64(time.Since(img.PriceAt).Seconds())
		resp.PriceAgeSeconds = &age
	}
	resp.Variant.Currency = v.currency
	resp.Variant.Lang = v.lang
	resp.Variant.Default = v.isDefault()
	return json.Marshal(resp)
}

// stats reports the cache, most-requested first — the hot set the
// refresher keeps warm is simply the first hot_set_size rows of it.
func (s *Service) stats(ctx context.Context, req []byte) ([]byte, error) {
	entries := s.reg.stats()
	return json.Marshal(map[string]any{
		"count":            len(entries),
		"hot_set_size":     s.cfg.HotSetSize,
		"cache_ttl":        s.cfg.CacheTTL.String(),
		"refresh_interval": s.cfg.RefreshInterval.String(),
		"workers":          s.cfg.Workers,
		"known_prices":     len(s.feed.symbols()),
		"entries":          entries,
	})
}

// invalidate drops one symbol's cached chart and deletes its file, so the
// next request renders fresh. Idempotent: invalidating something that
// isn't cached is not an error. Request: {"symbol": "usd"}.
func (s *Service) invalidate(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Symbol string `json:"symbol"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	symbol := normalizeSymbol(body.Symbol)
	if symbol == "" {
		return nil, fmt.Errorf("%w: missing \"symbol\"", core.ErrBadRequest)
	}
	dead := s.reg.forget(symbol)
	for _, img := range dead {
		s.retire(img)
	}
	return json.Marshal(map[string]any{"invalidated": len(dead) > 0, "symbol": symbol, "variants": len(dead)})
}

var _ core.Service = (*Service)(nil)
