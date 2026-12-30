package fortune

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// Config combines this service's own typed settings with the runtime
// handles main.go builds once and injects (see currency's Config for
// the convention this follows).
type Config struct {
	platformconfig.FortuneConfig
	Redis   *redis.Client
	Mongo   *mongo.Database
	Publish Publisher
}

const (
	// corpusCacheKey holds the full ordered ghazal corpus (see
	// Service.corpus) so hafez/daily selection doesn't hit Mongo on
	// every call. Invalidated by the sync agent whenever the corpus
	// actually changes (agent.go), and otherwise expires on its own.
	corpusCacheKey = "fortune:corpus"
	corpusCacheTTL = 10 * time.Minute
	// itemCacheTTL is longer than corpusCacheTTL: a single ghazal's text
	// is effectively immutable (plans/010 step 5, "Redis caching for
	// immutable poem/item responses"), unlike the corpus list which the
	// agent actively invalidates on change anyway.
	itemCacheTTL = time.Hour
)

type Service struct {
	store *Store
	agent *syncAgent
	cache *redis.Client // nil disables caching, not fatal
	loc   *time.Location
	now   func() time.Time
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Fatalf("fortune: mongo unavailable — the store depends on it, cannot start")
	}
	ctx := context.Background()
	coll := cfg.Mongo.Collection("fortunes")
	store, err := NewStore(ctx, coll)
	if err != nil {
		log.Fatalf("fortune: store init: %v", err)
	}

	loc := loadTehranLocation(cfg.Timezone)

	client := &ganjoorClient{
		baseURL:     cfg.SourceURL,
		http:        &http.Client{Timeout: cfg.Timeout},
		concurrency: cfg.SyncConcurrency,
	}

	return &Service{
		store: store,
		cache: cfg.Redis,
		loc:   loc,
		now:   time.Now,
		agent: &syncAgent{
			client:   client,
			store:    store,
			cache:    cfg.Redis,
			interval: cfg.SyncInterval,
			timeout:  cfg.SyncTimeout,
			publish:  cfg.Publish,
		},
	}
}

func (s *Service) Name() string    { return "fortune" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent { return []core.Agent{s.agent} }

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "hafez", Handler: s.hafez},
		{Name: "daily", Handler: s.daily},
		{Name: "item", Handler: s.item},
		{Name: "about", Handler: s.about},
	}
}

// corpus returns the full ordered ghazal list, from Redis when warm
// (see corpusCacheKey) and from Mongo otherwise, re-priming the cache on
// a miss. A nil cache just means every call falls through to Mongo.
func (s *Service) corpus(ctx context.Context) ([]Fortune, error) {
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, corpusCacheKey).Bytes(); err == nil {
			var items []Fortune
			if json.Unmarshal(cached, &items) == nil && len(items) > 0 {
				return items, nil
			}
		}
	}
	items, err := s.store.All(ctx)
	if err != nil {
		return nil, err
	}
	if s.cache != nil && len(items) > 0 {
		if data, err := json.Marshal(items); err == nil {
			s.cache.Set(ctx, corpusCacheKey, data, corpusCacheTTL)
		}
	}
	return items, nil
}

// hafez returns one Hafez ghazal chosen uniformly at random, via
// crypto/rand — no seed, no personal input, and this specific selection
// is never persisted or published (plans/010 step 3/4).
func (s *Service) hafez(ctx context.Context, req []byte) ([]byte, error) {
	corpus, err := s.corpus(ctx)
	if err != nil {
		return nil, err
	}
	if len(corpus) == 0 {
		return nil, fmt.Errorf("%w: fortune corpus is empty (initial sync may still be running)", core.ErrNotFound)
	}
	idx, err := RandomIndex(len(corpus))
	if err != nil {
		return nil, err
	}
	f := corpus[idx]
	f.Method = "random"
	f.Disclaimer = Disclaimer
	f.SelectedAt = s.now().UTC().Format(time.RFC3339)
	return json.Marshal(f)
}

type dailyRequest struct {
	Seed string `json:"seed"`
}

// daily returns the same ghazal for the same (seed, Tehran calendar
// date) pair — deterministic, but never stored: the seed is used only
// to compute an index for this one response (plans/010 step 3). An
// absent/empty seed is valid: it yields the day's shared "public"
// fortune rather than a per-anonymous-client one.
func (s *Service) daily(ctx context.Context, req []byte) ([]byte, error) {
	var body dailyRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	seed, err := ValidateSeed(body.Seed)
	if err != nil {
		return nil, err
	}
	corpus, err := s.corpus(ctx)
	if err != nil {
		return nil, err
	}
	if len(corpus) == 0 {
		return nil, fmt.Errorf("%w: fortune corpus is empty (initial sync may still be running)", core.ErrNotFound)
	}
	now := s.now()
	date := tehranDate(now, s.loc)
	idx, err := DailyIndex(len(corpus), seed, date)
	if err != nil {
		return nil, err
	}
	f := corpus[idx]
	f.Method = "daily"
	f.Date = date
	f.Disclaimer = Disclaimer
	f.SelectedAt = now.UTC().Format(time.RFC3339)
	return json.Marshal(f)
}

// item returns a single ghazal by ID: {"id": "ganjoor-2130"}. Cached in
// Redis since the underlying text never changes once synced (plans/010
// step 5).
func (s *Service) item(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	id := strings.TrimSpace(body.ID)
	if id == "" {
		return nil, fmt.Errorf("%w: missing \"id\"", core.ErrBadRequest)
	}

	cacheKey := "fortune:item:" + id
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, cacheKey).Bytes(); err == nil {
			return cached, nil
		}
	}

	f, ok, err := s.store.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, id)
	}
	f.Disclaimer = Disclaimer
	out, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, itemCacheTTL)
	}
	return out, nil
}

type aboutResponse struct {
	Service            string   `json:"service"`
	Description        string   `json:"description"`
	Disclaimer         string   `json:"disclaimer"`
	Source             string   `json:"source"`
	SourceURL          string   `json:"source_url"`
	License            string   `json:"license"`
	GhazalCount        int64    `json:"ghazal_count"`
	SelectionMethods   []string `json:"selection_methods"`
	InterpretationNote string   `json:"interpretation_note"`
}

// about is static provenance/policy information: what this service is,
// where the text comes from, and why interpretations aren't included
// (plans/010's STOP condition on unclear interpretation licensing).
func (s *Service) about(ctx context.Context, req []byte) ([]byte, error) {
	count, err := s.store.Count(ctx)
	if err != nil {
		return nil, err
	}
	resp := aboutResponse{
		Service:            "fortune",
		Description:        "فال حافظ — یک قابلیت فرهنگی و سرگرمی مبتنی بر غزلیات اصیل حافظ شیرازی، نه پیش‌بینی یا توصیهٔ قطعی.",
		Disclaimer:         Disclaimer,
		Source:             "ganjoor",
		SourceURL:          ganjoorSiteBaseURL + "/hafez/ghazal",
		License:            "public domain — کلاسیک فارسی، سرودهٔ حافظ شیرازی (قرن هشتم هجری)",
		GhazalCount:        count,
		SelectionMethods:   []string{"random", "daily"},
		InterpretationNote: "در حال حاضر هیچ تعبیر یا تفسیری ارائه نمی‌شود، چون منبع اصیل یا دارای مجوز روشنی برای آن یافت نشد؛ فقط متن اصلی غزل حافظ برگرفته از گنجور بازگردانده می‌شود.",
	}
	return json.Marshal(resp)
}
