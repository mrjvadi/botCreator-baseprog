package fortune

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/providerhttp"
	"baseprog/internal/platform/svcx"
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
	corpusCacheKey   = "fortune:corpus"
	corpusVersionKey = "fortune:corpus:version"
	corpusCacheTTL   = 10 * time.Minute
	// itemCacheTTL is longer than corpusCacheTTL: a single ghazal's text
	// is effectively immutable (plans/010 step 5, "Redis caching for
	// immutable poem/item responses"), unlike the corpus list which the
	// agent actively invalidates on change anyway.
	itemCacheTTL = time.Hour
)

type Service struct {
	store     *Store
	agent     *syncAgent
	cache     *redis.Client // nil disables caching, not fatal
	loc       *time.Location
	now       func() time.Time
	mu        sync.Mutex
	dailySnap map[string][]Fortune
	tzInvalid bool
	flight    svcx.Flight
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Printf("fortune: mongo unavailable; endpoints return unavailable and sync is disabled")
		loc, valid := loadTimezone(cfg.Timezone)
		return &Service{loc: loc, tzInvalid: !valid, now: time.Now}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	coll := cfg.Mongo.Collection("fortunes")
	store, err := NewStore(ctx, coll)
	if err != nil {
		log.Printf("fortune: store init failed (%v); endpoints return unavailable and sync is disabled", err)
		loc, valid := loadTimezone(cfg.Timezone)
		return &Service{loc: loc, tzInvalid: !valid, now: time.Now}
	}

	loc, tzOK := loadTimezone(cfg.Timezone)

	client := &ganjoorClient{
		baseURL:     cfg.SourceURL,
		http:        providerhttp.Client(&http.Client{Timeout: cfg.Timeout}),
		concurrency: cfg.SyncConcurrency,
	}

	svc := &Service{
		store: store,
		cache: cfg.Redis,
		loc:   loc, tzInvalid: !tzOK,
		now: time.Now,
		agent: &syncAgent{
			client:   client,
			store:    store,
			cache:    cfg.Redis,
			interval: cfg.SyncInterval,
			timeout:  cfg.SyncTimeout,
			publish:  cfg.Publish, box: outbox.New(cfg.Mongo, "fortune", cfg.Publish),
		},
	}
	// Outbox indexes are created in the wiring (NEWS-16 round-2
	// amendment): relay, pending-payload unique and sent TTL.
	if svc.agent.box != nil {
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := svc.agent.box.EnsureIndexes(ictx); err != nil {
			log.Printf("fortune: DEGRADED outbox indexes: %v", err)
		}
		icancel()
	}
	return svc
}

func (s *Service) Name() string    { return "fortune" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent {
	if s.agent == nil || s.store == nil {
		return nil
	}
	return []core.Agent{s.agent}
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "hafez", Handler: s.hafez},
		{Name: "daily", Handler: s.daily},
		{Name: "item", Handler: s.item},
		{Name: "about", Handler: s.about},
	}
}

// sanitizeSourceURLs re-validates the stored source_url of every ghazal
// on read (FORTUNE-02): normalize-on-write stops new foreign URLs, but a
// legacy or poisoned document in Mongo, the corpus cache, an item cache
// entry or a daily snapshot must never be served with a foreign
// source_url. Returns a copy so shared snapshots are never mutated.
func sanitizeSourceURLs(items []Fortune) []Fortune {
	out := make([]Fortune, len(items))
	for i, f := range items {
		f.SourceURL = providerhttp.ValidURL(f.SourceURL, "ganjoor.net")
		out[i] = f
	}
	return out
}

// corpus returns the full ordered ghazal list, from Redis when warm
// (see corpusCacheKey) and from Mongo otherwise, re-priming the cache on
// a miss. A nil cache just means every call falls through to Mongo.
func (s *Service) corpus(ctx context.Context) ([]Fortune, error) {
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, corpusCacheKey).Bytes(); err == nil {
			var items []Fortune
			if json.Unmarshal(cached, &items) == nil && len(items) > 0 {
				return sanitizeSourceURLs(items), nil
			}
		}
	}
	version := ""
	if s.cache != nil {
		version, _ = s.cache.Get(ctx, corpusVersionKey).Result()
	}
	loaded, err := s.flight.Do(ctx, "corpus", func() (any, error) {
		return s.store.All(ctx)
	})
	if err != nil {
		return nil, err
	}
	items := loaded.([]Fortune)
	if s.cache != nil && len(items) > 0 {
		// Do not re-prime a stale corpus over the agent's invalidation:
		// only cache if the version did not change while reading.
		if current, _ := s.cache.Get(ctx, corpusVersionKey).Result(); current == version {
			if data, err := json.Marshal(items); err == nil {
				if err := s.cache.Set(ctx, corpusCacheKey, data, corpusCacheTTL).Err(); err != nil {
					log.Printf("fortune: corpus cache set failed: %v", err)
				}
			}
		}
	}
	return sanitizeSourceURLs(items), nil
}

// hafez returns one Hafez ghazal chosen uniformly at random, via
// crypto/rand — no seed, no personal input, and this specific selection
// is never persisted or published (plans/010 step 3/4).
func (s *Service) hafez(ctx context.Context, req []byte) ([]byte, error) {
	if s.store == nil {
		return nil, fmt.Errorf("fortune store unavailable")
	}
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
	if s.tzInvalid {
		return nil, fmt.Errorf("fortune: daily unavailable: invalid configured timezone")
	}
	if s.store == nil {
		return nil, fmt.Errorf("fortune store unavailable")
	}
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
	now := s.now()
	date := tehranDate(now, s.loc)
	corpus, err := s.dailyCorpus(ctx, date)
	if err != nil {
		return nil, err
	}
	if len(corpus) == 0 {
		return nil, fmt.Errorf("%w: fortune corpus is empty (initial sync may still be running)", core.ErrNotFound)
	}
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
	if s.store == nil {
		return nil, fmt.Errorf("fortune store unavailable")
	}
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	id := strings.TrimSpace(body.ID)
	if id == "" || len(id) > 64 {
		return nil, fmt.Errorf("%w: missing or invalid \"id\"", core.ErrBadRequest)
	}

	cacheKey := "fortune:item:" + id
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, cacheKey).Bytes(); err == nil {
			// Re-validate source_url on the cached entry too: a poisoned
			// or legacy cache value must not serve a foreign URL. An
			// unparseable entry falls through to the store.
			var f Fortune
			if json.Unmarshal(cached, &f) == nil && f.ID == id {
				f.SourceURL = providerhttp.ValidURL(f.SourceURL, "ganjoor.net")
				if out, err := json.Marshal(f); err == nil {
					return out, nil
				}
			}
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
	f.SourceURL = providerhttp.ValidURL(f.SourceURL, "ganjoor.net")
	out, err := json.Marshal(f)
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		if err := s.cache.Set(ctx, cacheKey, out, itemCacheTTL).Err(); err != nil {
			log.Printf("fortune: item cache set failed: %v", err)
		}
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
	if s.store == nil {
		return nil, fmt.Errorf("fortune store unavailable")
	}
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

// dailyCorpus freezes the corpus snapshot for one Tehran date, so a
// sync landing mid-day cannot change that day's daily ghazal
// (E2-P1-04). The snapshot lives in Redis when available (48h TTL);
// without Redis the in-process snapshot still covers this instance.

func (s *Service) dailyCorpus(ctx context.Context, date string) ([]Fortune, error) {
	key := "fortune:daily-snapshot:" + date
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			var items []Fortune
			if json.Unmarshal(cached, &items) == nil && len(items) > 0 {
				return sanitizeSourceURLs(items), nil
			}
		}
	} else {
		s.mu.Lock()
		items, ok := s.dailySnap[date]
		s.mu.Unlock()
		if ok && len(items) > 0 {
			return sanitizeSourceURLs(items), nil
		}
	}
	items, err := s.corpus(ctx)
	if err != nil || len(items) == 0 {
		return items, err
	}
	if s.cache != nil {
		if data, err := json.Marshal(items); err == nil {
			// SetNX: the first snapshot of the day wins.
			if err := s.cache.SetNX(ctx, key, data, 48*time.Hour).Err(); err != nil {
				log.Printf("fortune: daily snapshot set failed: %v", err)
			} else if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
				var frozen []Fortune
				if json.Unmarshal(cached, &frozen) == nil && len(frozen) > 0 {
					return sanitizeSourceURLs(frozen), nil
				}
			}
		}
	} else {
		s.mu.Lock()
		s.dailySnap = map[string][]Fortune{date: items}
		s.mu.Unlock()
	}
	return sanitizeSourceURLs(items), nil
}
