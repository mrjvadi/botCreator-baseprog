package dictionary

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// flexInt decodes a JSON number or a numeric string as an int — see
// news/service.go's flexInt for why (HTTP GET folds query params into the
// request body as strings).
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

// cacheTTL bounds how long a successful lookup/search response is served
// from Redis before the next call re-checks the store/provider — short on
// purpose, this is a read-load shock absorber, not a source of truth (the
// Mongo store is).
const cacheTTL = 30 * time.Second

// Config combines this service's own typed settings with the runtime
// handles main.go builds once and injects (see currency's Config for
// the convention this follows).
type Config struct {
	platformconfig.DictionaryConfig
	Redis   *redis.Client
	Mongo   *mongo.Database
	Publish Publisher
}

type Service struct {
	store     *Store
	agent     *syncAgent
	cache     *redis.Client // nil disables caching
	providers []provider    // in lookup preference order
	languages map[string]string
	publish   Publisher
	timeout   time.Duration
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Fatalf("dictionary: mongo unavailable — the store depends on it, cannot start")
	}
	ctx := context.Background()
	coll := cfg.Mongo.Collection("dictionary_entries")
	store, err := NewStore(ctx, coll)
	if err != nil {
		log.Fatalf("dictionary: store init: %v", err)
	}

	languages := parseLanguageSet(strings.Join(cfg.Languages, ","))
	httpClient := &http.Client{Timeout: cfg.Timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("dictionary: too many redirects")
		}
		if !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			return fmt.Errorf("dictionary: cross-host redirect refused")
		}
		return nil
	}}

	enabled := providerSet(strings.Join(cfg.Providers, ","))
	var mw *mediaWikiProvider
	var providers []provider
	if enabled["mediawiki"] && !validProviderBaseURL(cfg.MediaWiki.BaseURL) {
		log.Printf("dictionary: mediawiki base URL is not https; provider disabled")
	} else if enabled["mediawiki"] {
		mw = &mediaWikiProvider{
			baseURL:   cfg.MediaWiki.BaseURL,
			userAgent: cfg.UserAgent, http: httpClient, retryBase: 200 * time.Millisecond,
		}
		providers = append(providers, mw)
	}
	if enabled["dictionaryapi"] && !validProviderBaseURL(cfg.DictionaryAPI.BaseURL) {
		log.Printf("dictionary: dictionaryapi base URL is not https; provider disabled")
	} else if enabled["dictionaryapi"] {
		providers = append(providers, &dictionaryAPIProvider{
			baseURL:   cfg.DictionaryAPI.BaseURL,
			userAgent: cfg.UserAgent, http: httpClient, retryBase: 200 * time.Millisecond,
		})
	}

	svc := &Service{
		store: store, cache: cfg.Redis, providers: providers,
		languages: languages, publish: cfg.Publish, timeout: cfg.Timeout,
	}

	syncLanguages := filterLanguages(cfg.SyncLanguages, languages)
	svc.agent = &syncAgent{
		words: cfg.SyncWords, languages: syncLanguages, providers: providers, store: store,
		interval: cfg.FetchInterval,
		timeout:  cfg.CycleTimeout,
		publish:  cfg.Publish,
	}
	return svc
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
func filterLanguages(codes []string, allowed map[string]string) []string {
	var out []string
	for _, c := range codes {
		if _, ok := allowed[strings.ToLower(c)]; ok {
			out = append(out, strings.ToLower(c))
		}
	}
	return out
}

func (s *Service) Name() string    { return "dictionary" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	if s.agent == nil {
		return nil
	}
	return []core.Agent{s.agent}
}
func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "lookup", Handler: s.lookup},
		{Name: "search", Handler: s.search},
		{Name: "languages", Handler: s.languagesEndpoint},
		{Name: "related", Handler: s.related},
	}
}

// providerByName looks up one of this service's configured providers by
// name, for when a caller pins the lookup to a specific source.
func (s *Service) providerByName(name string) (provider, bool) {
	for _, p := range s.providers {
		if p.Name() == name {
			return p, true
		}
	}
	return nil, false
}

func (s *Service) validateLanguage(raw string) (string, error) {
	code := strings.ToLower(strings.TrimSpace(raw))
	if code == "" {
		return "", fmt.Errorf("%w: language is required", core.ErrBadRequest)
	}
	if _, ok := s.languages[code]; !ok {
		return "", fmt.Errorf("%w: unsupported language %q", core.ErrBadRequest, code)
	}
	return code, nil
}

// resolveProviders returns the ordered list of providers to try for a
// lookup: either the one the caller pinned, or every configured provider in
// preference order (mediawiki before the dictionaryapi.dev fallback, per
// New()'s registration order).
func (s *Service) resolveProviders(raw string) ([]provider, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return s.providers, nil
	}
	p, ok := s.providerByName(name)
	if !ok {
		return nil, fmt.Errorf("%w: unknown provider %q", core.ErrBadRequest, name)
	}
	return []provider{p}, nil
}

// resolve is the shared "get entries for this word/language, from cache,
// then the store, then a bounded live provider call, upserting and
// publishing whatever changed" path used by both lookup and related.
func (s *Service) resolve(ctx context.Context, wordDisplay, wordKey, language string, providers []provider, providerFilter string) ([]Entry, error) {
	entries, err := s.store.ByWord(ctx, wordKey, language, providerFilter)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		return entries, nil
	}

	// Nothing stored yet — a bounded, request-time live fetch. Fail-open
	// only applies to the cache above this; a provider failure here is a
	// real miss, not silently ignored, but trying the *next* configured
	// provider before giving up is not "silent translation" — every
	// provider tried is still answering for the exact requested language.
	fetchCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	for _, p := range providers {
		fetched, lookupErr := p.Lookup(fetchCtx, wordDisplay, language)
		if lookupErr != nil {
			continue
		}
		now := nowUTC()
		batch := make(map[string]Entry, len(fetched))
		for _, e := range fetched {
			e.UpdatedAt = now
			batch[e.ID] = e
		}
		changed, upsertErr := s.store.UpsertAll(ctx, batch)
		if upsertErr != nil {
			log.Printf("dictionary: upsert %q/%s: %v", wordDisplay, language, upsertErr)
		} else if s.publish != nil && len(changed) > 0 {
			if data, marshalErr := json.Marshal(changed); marshalErr == nil {
				s.publish("events.dictionary.updated", data)
			}
		}
		return fetched, nil
	}
	return nil, nil
}

func lookupCacheKey(kind, wordKey, language, provider string) string {
	return fmt.Sprintf("dictionary:%s:%s:%s:%s", kind, language, wordKey, provider)
}

type lookupRequest struct {
	Word     string `json:"word"`
	Language string `json:"language"`
	Provider string `json:"provider"`
}

// lookup returns every sense (one per part of speech) of a word in one
// language: {"word":"cat","language":"en","provider":"mediawiki"} (provider
// optional). Unknown word/language combinations are a 404, never a
// best-effort guess from a different language.
func (s *Service) lookup(ctx context.Context, req []byte) ([]byte, error) {
	var body lookupRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	wordDisplay, wordKey, err := normalizeWord(body.Word)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", core.ErrBadRequest, err)
	}
	language, err := s.validateLanguage(body.Language)
	if err != nil {
		return nil, err
	}
	providers, err := s.resolveProviders(body.Provider)
	if err != nil {
		return nil, err
	}
	providerFilter := strings.ToLower(strings.TrimSpace(body.Provider))

	cacheKey := lookupCacheKey("lookup", wordKey, language, providerFilter)
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			return cached, nil
		}
	}

	entries, err := s.resolve(ctx, wordDisplay, wordKey, language, providers, providerFilter)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: no %q definition found for %q", core.ErrNotFound, language, wordDisplay)
	}

	out, err := json.Marshal(map[string]any{"word": wordDisplay, "language": language, "count": len(entries), "entries": entries})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, cacheTTL)
	}
	return out, nil
}

// related returns the deduplicated related terms (synonyms/antonyms, where
// the source provides them) across every sense of a word/language — 404
// only when the word itself has no entry at all; a found word with no
// related terms returns an empty list.
func (s *Service) related(ctx context.Context, req []byte) ([]byte, error) {
	var body lookupRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	wordDisplay, wordKey, err := normalizeWord(body.Word)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", core.ErrBadRequest, err)
	}
	language, err := s.validateLanguage(body.Language)
	if err != nil {
		return nil, err
	}
	providers, err := s.resolveProviders(body.Provider)
	if err != nil {
		return nil, err
	}
	providerFilter := strings.ToLower(strings.TrimSpace(body.Provider))

	cacheKey := lookupCacheKey("related", wordKey, language, providerFilter)
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			return cached, nil
		}
	}

	entries, err := s.resolve(ctx, wordDisplay, wordKey, language, providers, providerFilter)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%w: no %q definition found for %q", core.ErrNotFound, language, wordDisplay)
	}
	related := dedupeStrings(flattenRelated(entries))
	out, err := json.Marshal(map[string]any{"word": wordDisplay, "language": language, "related": related})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, cacheTTL)
	}
	return out, nil
}
func flattenRelated(entries []Entry) []string {
	var out []string
	for _, e := range entries {
		out = append(out, e.Related...)
	}
	return out
}

type searchRequest struct {
	Query string  `json:"q"`
	Limit flexInt `json:"limit"`
	Skip  flexInt `json:"skip"`
}

// search returns candidate word titles (not full definitions) matching a
// query prefix, live against the mediawiki provider's search action — it
// does not read/write the local store, and it is capped at maxSearchHits.
// skip pages through MediaWiki's own sroffset, matching the limit/skip
// pagination convention used by movies/jokes search.
func (s *Service) search(ctx context.Context, req []byte) ([]byte, error) {
	var body searchRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	query := strings.TrimSpace(body.Query)
	if query == "" {
		return nil, fmt.Errorf("%w: \"q\" is required", core.ErrBadRequest)
	}
	if body.Limit < 0 || body.Skip < 0 {
		return nil, fmt.Errorf("%w: limit and skip must not be negative", core.ErrBadRequest)
	}
	limit := int(body.Limit)
	if limit <= 0 || limit > maxSearchHits {
		limit = maxSearchHits
	}
	skip := int(body.Skip)
	mw, ok := s.providerByName("mediawiki")
	if !ok {
		return nil, fmt.Errorf("%w: search requires the mediawiki provider, which is disabled", core.ErrBadRequest)
	}
	searcher, ok := mw.(*mediaWikiProvider)
	if !ok {
		return nil, fmt.Errorf("%w: search is unavailable", core.ErrBadRequest)
	}

	cacheKey := fmt.Sprintf("dictionary:search:%s:%d:%d", strings.ToLower(query), limit, skip)
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			return cached, nil
		}
	}
	fetchCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	words, err := searcher.Search(fetchCtx, query, limit, skip)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(map[string]any{"query": query, "count": len(words), "limit": limit, "skip": skip, "words": words})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, cacheTTL)
	}
	return out, nil
}

type languageInfo struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// languagesEndpoint returns the configured, validated language whitelist
// (DICTIONARY_LANGUAGES) — the exact set validateLanguage accepts.
func (s *Service) languagesEndpoint(_ context.Context, _ []byte) ([]byte, error) {
	out := make([]languageInfo, 0, len(s.languages))
	for code, name := range s.languages {
		out = append(out, languageInfo{Code: code, Name: name})
	}
	sortLanguageInfo(out)
	return json.Marshal(map[string]any{"count": len(out), "languages": out})
}

func sortLanguageInfo(out []languageInfo) {
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
}
