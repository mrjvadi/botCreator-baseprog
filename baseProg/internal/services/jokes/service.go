package jokes

import (
	"context"
	"encoding/json"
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
)

// flexInt decodes a JSON number or a numeric string as an int — HTTP GET
// requests fold query params into the request body as strings (see
// httpapi.buildRequest), while NATS/direct JSON callers naturally send a
// real number; this accepts either. Each service keeps its own copy (see
// news/movies/currency) rather than sharing one — internal/platform/env
// is for env vars, not per-request decoding helpers.
type flexInt int

func (n *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("flexInt: %q is not a number: %w", s, err)
	}
	*n = flexInt(v)
	return nil
}

type flexBool bool

func (b *flexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	v, err := strconv.ParseBool(s)
	if err != nil {
		return fmt.Errorf("flexBool: %q is not a boolean: %w", s, err)
	}
	*b = flexBool(v)
	return nil
}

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

type Service struct {
	store           *Store
	agent           *syncAgent
	cache           *redis.Client // nil disables caching
	allowUnsafe     bool
	defaultLanguage string
}

func providerSet(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, name := range strings.Split(raw, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			out[name] = true
		}
	}
	return out
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Fatalf("jokes: mongo unavailable — the store depends on it, cannot start")
	}
	ctx := context.Background()
	coll := cfg.Mongo.Collection("jokes")
	if cfg.Elasticsearch != nil {
		if err := ensureJokesIndex(ctx, cfg.Elasticsearch); err != nil {
			log.Printf("jokes: elasticsearch index unavailable (%v) — search will error until it's reachable", err)
		}
	}
	store, err := NewStore(ctx, coll, cfg.Elasticsearch)
	if err != nil {
		log.Fatalf("jokes: store init: %v", err)
	}

	// AllowUnsafe is the single global gate: false (the default) makes
	// unsafe content impossible to ingest OR retrieve, regardless of what
	// any request asks for — see agent.go's acceptable() and this file's
	// resolveSafe().
	allowUnsafe := cfg.AllowUnsafe
	httpTimeout := cfg.Timeout

	providerNames := providerSet(strings.Join(cfg.Providers, ","))
	var providers []jokeFetcher
	if providerNames["corpus"] {
		providers = append(providers, &corpusProvider{path: cfg.CorpusFile})
	}
	if providerNames["jokeapi"] {
		providers = append(providers, &jokeAPIProvider{
			baseURL:   cfg.JokeAPI.BaseURL,
			http:      &http.Client{Timeout: httpTimeout},
			languages: cfg.JokeAPILanguages,
			amount:    cfg.JokeAPIAmount,
			safeMode:  !allowUnsafe,
		})
	}
	if providerNames["icanhazdadjoke"] {
		providers = append(providers, &dadJokeProvider{
			baseURL:   cfg.DadJoke.BaseURL,
			http:      &http.Client{Timeout: httpTimeout},
			userAgent: cfg.UserAgent,
			pages:     cfg.DadJokePages,
		})
	}
	if len(providers) == 0 {
		log.Printf("jokes: no providers enabled (JOKES_PROVIDERS=%q); the corpus/sync agent will do nothing", strings.Join(cfg.Providers, ","))
	}

	return &Service{
		store: store,
		agent: &syncAgent{
			providers:   providers,
			store:       store,
			es:          cfg.Elasticsearch,
			allowUnsafe: allowUnsafe,
			interval:    cfg.FetchInterval,
			timeout:     cfg.CycleTimeout,
			publish:     cfg.Publish,
		},
		cache:           cfg.Redis,
		allowUnsafe:     allowUnsafe,
		defaultLanguage: cfg.DefaultLanguage,
	}
}

func (s *Service) Name() string    { return "jokes" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent { return []core.Agent{s.agent} }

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

func jokeCacheKey(endpoint string, f Filter, count int) string {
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
	return "jokes:" + endpoint + ":" + v.Encode()
}

type randomRequest struct {
	Language string    `json:"language"`
	Category string    `json:"category"`
	Safe     *flexBool `json:"safe"`
	Count    flexInt   `json:"count"`
}

// random returns 1..count random jokes matching the optional filters:
// {"language":"en","category":"pun","safe":true,"count":3}. Language
// defaults to JOKES_DEFAULT_LANGUAGE when omitted, so an unqualified call
// gets a predictable language instead of a random mix; category and
// count are unrestricted (count capped at 10) when omitted.
func (s *Service) random(ctx context.Context, req []byte) ([]byte, error) {
	var body randomRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Count < 0 {
		return nil, fmt.Errorf("%w: count must not be negative", core.ErrBadRequest)
	}
	count := int(body.Count)
	if count == 0 {
		count = 1
	}
	if count > 10 {
		count = 10
	}
	language := strings.TrimSpace(body.Language)
	if language == "" {
		language = s.defaultLanguage
	}

	f := Filter{Language: language, Category: strings.TrimSpace(body.Category), Safe: s.resolveSafe(boolPtr(body.Safe)), Limit: count}
	key := jokeCacheKey("random", f, count)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}

	jokes, err := s.store.Random(ctx, f, count)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(map[string]any{"count": len(jokes), "jokes": jokes})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, key, out, cacheTTL)
	}
	return out, nil
}

func boolPtr(b *flexBool) *bool {
	if b == nil {
		return nil
	}
	v := bool(*b)
	return &v
}

// item returns a single joke by content ID: {"id": "<sha256>"}. Even a
// directly-guessed or leaked ID for an unsafe joke 404s when unsafe
// access isn't allowed — the safety gate applies here too, not just to
// random/search, so there's no bypass via a known ID.
func (s *Service) item(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.ID == "" {
		return nil, fmt.Errorf("%w: missing \"id\"", core.ErrBadRequest)
	}
	j, ok, err := s.store.Get(ctx, body.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	if !j.Safe && !s.allowUnsafe {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	return json.Marshal(j)
}

type searchRequest struct {
	Query    string    `json:"q"`
	Language string    `json:"language"`
	Category string    `json:"category"`
	Safe     *flexBool `json:"safe"`
	Limit    flexInt   `json:"limit"`
	Skip     flexInt   `json:"skip"`
}

// search queries only the local MongoDB catalog, filtered by q/language/
// category/safe with limit/skip pagination (limit capped at 200). Unlike
// random, language is unrestricted by default — an explicit search
// implies the caller already knows what they're looking for.
func (s *Service) search(ctx context.Context, req []byte) ([]byte, error) {
	var body searchRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit < 0 || body.Skip < 0 {
		return nil, fmt.Errorf("%w: limit and skip must not be negative", core.ErrBadRequest)
	}
	limit := int(body.Limit)
	if limit > 200 {
		limit = 200
	}

	f := Filter{
		Query: strings.TrimSpace(body.Query), Language: strings.TrimSpace(body.Language),
		Category: strings.TrimSpace(body.Category), Safe: s.resolveSafe(boolPtr(body.Safe)),
		Limit: limit, Skip: int(body.Skip),
	}
	key := jokeCacheKey("search", f, 0)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			return cached, nil
		}
	}

	jokes, err := s.store.Search(ctx, f)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(map[string]any{"count": len(jokes), "jokes": jokes})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, key, out, cacheTTL)
	}
	return out, nil
}

// categories lists distinct category names. safe (optional, same
// semantics as random/search) restricts to categories that have at least
// one safe joke; unsafe-only categories only appear when
// JOKES_ALLOW_UNSAFE=true and the caller explicitly passed safe:false.
func (s *Service) categories(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Safe *flexBool `json:"safe"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	safe := s.resolveSafe(boolPtr(body.Safe))
	cats, err := s.store.Categories(ctx, safe != nil)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"count": len(cats), "categories": cats})
}
