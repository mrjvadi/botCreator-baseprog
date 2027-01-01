package jokes

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	urlpkg "net/url"
	"strconv"
	"strings"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/providerhttp"
	"baseprog/internal/platform/svcx"
)

// flexInt decodes a JSON number or a numeric string as an int — HTTP GET
// requests fold query params into the request body as strings (see
// httpapi.buildRequest), while NATS/direct JSON callers naturally send a
// real number; this accepts either. Each service keeps its own copy (see
// news/movies/currency) rather than sharing one — internal/platform/env
// is for env vars, not per-request decoding helpers.
type flexInt = svcx.FlexInt

type flexBool = svcx.FlexBool

// Config combines this service's own typed settings with the runtime
// handles main.go builds once and injects (see currency's Config for
// the convention this follows).
type Config struct {
	platformconfig.JokesConfig
	Redis         *redis.Client
	Mongo         *mongo.Database
	Elasticsearch *elasticsearch.Client
	Publish       Publisher
}

// cacheTTL is how long random/search responses stay cached in Redis —
// short on purpose (see plan 009 step 4): jokes only change once per
// JOKES_FETCH_INTERVAL, so this is a read-load shock absorber, not a
// source of truth. It also caps how "stale" a repeated /random call can
// feel within the TTL window.
const cacheTTL = 10 * time.Second

// searchCacheVersionKey versions every cached search response: the sync
// agent bumps it whenever a cycle removes or changes jokes, orphaning
// stale entries so a deleted/unsafe joke is never served from cache
// until TTL expiry (E2-P1-03). Pre-version keys are never read.
const searchCacheVersionKey = "jokes:search:version"

type Service struct {
	flight          svcx.Flight
	store           *Store
	agent           *syncAgent
	cache           *redis.Client // nil disables caching
	allowUnsafe     bool
	defaultLanguage string
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Printf("jokes: mongo unavailable; endpoints return unavailable and ingestion is disabled")
		return &Service{allowUnsafe: cfg.AllowUnsafe, defaultLanguage: cfg.DefaultLanguage}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	coll := cfg.Mongo.Collection("jokes")
	if cfg.Elasticsearch != nil {
		if err := ensureJokesIndex(ctx, cfg.Elasticsearch); err != nil {
			log.Printf("jokes: elasticsearch index unavailable (%v) — search will error until it's reachable", err)
		}
	}
	store, err := NewStore(ctx, coll, cfg.Elasticsearch)
	if err != nil {
		log.Printf("jokes: store init failed (%v); endpoints return unavailable and ingestion is disabled", err)
		return &Service{allowUnsafe: cfg.AllowUnsafe, defaultLanguage: cfg.DefaultLanguage}
	}

	// AllowUnsafe is the single global gate: false (the default) makes
	// unsafe content impossible to ingest OR retrieve, regardless of what
	// any request asks for — see agent.go's acceptable() and this file's
	// resolveSafe().
	allowUnsafe := cfg.AllowUnsafe
	httpTimeout := cfg.Timeout

	providerNames := svcx.ProviderSet(strings.Join(cfg.Providers, ","))
	var providers []jokeFetcher
	if providerNames["corpus"] {
		providers = append(providers, &corpusProvider{path: cfg.CorpusFile})
	}
	if providerNames["jokeapi"] {
		providers = append(providers, &jokeAPIProvider{
			baseURL:   cfg.JokeAPI.BaseURL,
			http:      providerhttp.Client(&http.Client{Timeout: httpTimeout}),
			languages: cfg.JokeAPILanguages,
			amount:    cfg.JokeAPIAmount,
			safeMode:  !allowUnsafe,
		})
	}
	if providerNames["icanhazdadjoke"] {
		providers = append(providers, &dadJokeProvider{
			baseURL:   cfg.DadJoke.BaseURL,
			http:      providerhttp.Client(&http.Client{Timeout: httpTimeout}),
			userAgent: cfg.UserAgent,
			pages:     cfg.DadJokePages,
		})
	}
	if len(providers) == 0 {
		log.Printf("jokes: no providers enabled (JOKES_PROVIDERS=%q); the corpus/sync agent will do nothing", strings.Join(cfg.Providers, ","))
	}

	svc := &Service{
		store: store,
		agent: &syncAgent{
			providers:   providers,
			store:       store,
			es:          cfg.Elasticsearch,
			cache:       cfg.Redis,
			allowUnsafe: allowUnsafe,
			interval:    cfg.FetchInterval,
			timeout:     cfg.CycleTimeout,
			publish:     cfg.Publish, box: outbox.New(cfg.Mongo, "jokes", cfg.Publish),
		},
		cache:           cfg.Redis,
		allowUnsafe:     allowUnsafe,
		defaultLanguage: cfg.DefaultLanguage,
	}
	// Outbox indexes are created in the wiring (NEWS-16 round-2
	// amendment): relay, pending-payload unique and sent TTL.
	if svc.agent.box != nil {
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := svc.agent.box.EnsureIndexes(ictx); err != nil {
			log.Printf("jokes: DEGRADED outbox indexes: %v", err)
		}
		icancel()
	}
	return svc
}

func (s *Service) Name() string    { return "jokes" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent {
	if s.agent == nil || s.store == nil {
		return nil
	}
	return []core.Agent{s.agent}
}

func (s *Service) unavailable() error {
	if s.store == nil {
		return fmt.Errorf("jokes store unavailable")
	}
	return nil
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "random", Handler: s.random},
		{Name: "item", Handler: s.item},
		{Name: "search", Handler: s.search},
		{Name: "categories", Handler: s.categories},
	}
}

// resolveSafe turns a request's optional "safe" flag into the effective
// filter to apply: nil (unrestricted, both safe and unsafe content) is
// only ever returned when JOKES_ALLOW_UNSAFE=true AND the caller
// explicitly passed safe:false. Every other case — unsafe access
// disabled, or no explicit request, or an explicit safe:true — resolves
// to &true. This is what makes unsafe content "impossible by default"
// (plan 009's done criterion) at the query layer, on top of agent.go
// already refusing to store it in the first place.
func (s *Service) resolveSafe(requested *bool) *bool {
	trueVal := true
	if !s.allowUnsafe {
		return &trueVal
	}
	if requested == nil || *requested {
		return &trueVal
	}
	return nil
}

func jokeCacheKey(endpoint, version string, f Filter, count int) string {
	v := urlpkg.Values{}
	v.Set("q", f.Query)
	v.Set("language", f.Language)
	v.Set("category", f.Category)
	if f.Safe != nil {
		v.Set("safe", strconv.FormatBool(*f.Safe))
	} else {
		v.Set("safe", "any")
	}
	v.Set("limit", strconv.Itoa(f.Limit))
	v.Set("skip", strconv.Itoa(f.Skip))
	if count > 0 {
		v.Set("count", strconv.Itoa(count))
	}
	sum := sha256.Sum256([]byte(v.Encode()))
	return "jokes:" + endpoint + ":v" + version + ":" + hex.EncodeToString(sum[:])
}

type randomRequest struct {
	Language string    `json:"language"`
	Category string    `json:"category"`
	Safe     *flexBool `json:"safe"`
	Count    flexInt   `json:"count"`
}

func boolPtr(b *flexBool) *bool {
	if b == nil {
		return nil
	}
	v := bool(*b)
	return &v
}

type searchRequest struct {
	Query    string    `json:"q"`
	Language string    `json:"language"`
	Category string    `json:"category"`
	Safe     *flexBool `json:"safe"`
	Limit    flexInt   `json:"limit"`
	Skip     flexInt   `json:"skip"`
}
