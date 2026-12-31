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

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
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
type (
	FileSaver   func(data []byte, filename, contentType string) (id, url string, err error)
	FileDeleter func(id string) error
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
		rasterize:  runResvg(c.ResvgPath),
	}

	// Both of these are started here rather than from an agent, because
	// both are needed on a process that runs no agents at all: an API-only
	// role still has to answer chart requests, and answering one means
	// having a price for it and a worker to render it. The pool's context
	// is rooted at Background and cancelled by Close, which in the server
	// means "when the process ends" — its jobs are individually bounded by
	// RenderTimeout, so there is nothing to drain.
	unsub, err := s.feed.subscribe(cfg.Subscribe)
	if err != nil {
		log.Printf("chart: price subscription unavailable (%v) — falling back to direct queries", err)
	}
	s.unsubscribe = unsub

	ctx, cancel := context.WithCancel(context.Background())
	s.stopWorkers = cancel
	s.startWorkers(ctx)

	return s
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
	return []core.Endpoint{
		{Name: "get", Handler: s.get},

		// Operational surface, NATS-only: what is cached, how popular it
		// is and what failed last are the shape of this platform's
		// traffic, and invalidate lets anything drop a chart it knows is
		// wrong. None of that belongs behind a customer API key.
		{Name: "stats", Handler: s.stats, Internal: true},
		{Name: "invalidate", Handler: s.invalidate, Internal: true, Write: true},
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
	img, cached, err := s.image(ctx, v)
	if err != nil {
		return nil, err
	}
	return json.Marshal(getResponse{
		Symbol:     normalizeSymbol(body.Symbol),
		URL:        img.URL,
		FileID:     img.FileID,
		Width:      img.Width,
		Height:     img.Height,
		Price:      img.Price,
		Currency:   img.Currency,
		RenderedAt: img.RenderedAt,
		Cached:     cached,
	})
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
