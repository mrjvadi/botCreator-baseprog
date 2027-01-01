package dictionary

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	"baseprog/internal/platform/outbox"
	"baseprog/internal/platform/svcx"
	"baseprog/internal/platform/traffic"
)

// flexInt decodes a JSON number or a numeric string as an int — see
// news/service.go's flexInt for why (HTTP GET folds query params into the
// request body as strings).
type flexInt = svcx.FlexInt

// cacheTTL bounds how long a successful lookup/search response is served
// from Redis before the next call re-checks the store/provider — short on
// purpose, this is a read-load shock absorber, not a source of truth (the
// Mongo store is).
const cacheTTL = 30 * time.Second

const negativeCacheTTL = 60 * time.Second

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
	degraded  bool
	store     *Store
	agent     *syncAgent
	cache     *redis.Client // nil disables caching
	providers []provider    // in lookup preference order
	languages map[string]string
	publish   Publisher
	timeout   time.Duration
}

func New(cfg Config) *Service {
	// No log.Fatalf (D2-P2-15): missing Mongo degrades loudly.
	if cfg.Mongo == nil {
		log.Printf("dictionary: DEGRADED mongo unavailable; endpoints unavailable")
		return &Service{cache: cfg.Redis, degraded: true, languages: map[string]string{}, timeout: cfg.Timeout}
	}
	ctx := context.Background()
	coll := cfg.Mongo.Collection("dictionary_entries")
	store, err := NewStore(ctx, coll)
	if err != nil {
		log.Printf("dictionary: DEGRADED store init failed: %v", err)
		return &Service{cache: cfg.Redis, degraded: true, languages: map[string]string{}, timeout: cfg.Timeout}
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

	enabled := svcx.ProviderSet(strings.Join(cfg.Providers, ","))
	var mw *mediaWikiProvider
	var providers []provider
	if enabled["mediawiki"] && !validProviderBaseURLFor("mediawiki", cfg.MediaWiki.BaseURL) {
		log.Printf("dictionary: mediawiki base URL is not https; provider disabled")
	} else if enabled["mediawiki"] {
		mw = &mediaWikiProvider{
			baseURL:   cfg.MediaWiki.BaseURL,
			userAgent: cfg.UserAgent, http: httpClient, retryBase: 200 * time.Millisecond, attempts: cfg.Retry.MaxAttempts,
		}
		providers = append(providers, mw)
	}
	if enabled["dictionaryapi"] && !validProviderBaseURLFor("dictionaryapi", cfg.DictionaryAPI.BaseURL) {
		log.Printf("dictionary: dictionaryapi base URL is not https; provider disabled")
	} else if enabled["dictionaryapi"] {
		providers = append(providers, &dictionaryAPIProvider{
			baseURL:   cfg.DictionaryAPI.BaseURL,
			userAgent: cfg.UserAgent, http: httpClient, retryBase: 200 * time.Millisecond, attempts: cfg.Retry.MaxAttempts,
		})
	}

	if len(languages) == 0 || len(providers) == 0 {
		log.Printf("dictionary: DEGRADED empty configuration: languages=%d providers=%d; lookups will fail loudly, never silently", len(languages), len(providers))
	}
	svc := &Service{
		degraded: len(languages) == 0 || len(providers) == 0,
		store:    store, cache: cfg.Redis, providers: providers,
		languages: languages, publish: cfg.Publish, timeout: cfg.Timeout,
	}

	if svc.degraded {
		// Degraded is behaviour, not only a log line
		// (DICTIONARY-15 round-2 amendment): no sync agent is
		// built and lookup/search/related are unavailable.
		return svc
	}
	syncLanguages := filterLanguages(cfg.SyncLanguages, languages)
	svc.agent = &syncAgent{
		words: cfg.SyncWords, languages: syncLanguages, providers: providers, store: store,
		interval: cfg.FetchInterval,
		timeout:  cfg.CycleTimeout,
		publish:  cfg.Publish,
		box:      outbox.New(cfg.Mongo, "dictionary", cfg.Publish),
	}
	// Outbox indexes are created in the wiring (NEWS-16 round-2
	// amendment): relay, pending-payload unique and sent TTL.
	if svc.agent.box != nil {
		ictx, icancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := svc.agent.box.EnsureIndexes(ictx); err != nil {
			log.Printf("dictionary: DEGRADED outbox indexes: %v", err)
		}
		icancel()
	}
	return svc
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
	if s.degraded || s.agent == nil {
		return nil
	}
	return []core.Agent{s.agent}
}
func (s *Service) unavailable(_ context.Context, _ []byte) ([]byte, error) {
	return nil, fmt.Errorf("dictionary: unavailable (degraded configuration or store)")
}

func (s *Service) Endpoints() []core.Endpoint {
	if s.degraded || s.store == nil {
		return []core.Endpoint{
			{Name: "lookup", Handler: s.unavailable},
			{Name: "search", Handler: s.unavailable},
			{Name: "languages", Handler: s.languagesEndpoint},
			{Name: "related", Handler: s.unavailable},
		}
	}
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

// entryFreshness bounds how old a stored entry may be before a
// lookup tries a live refresh (D2-P1-08). A failed refresh serves
// the stale entry; it never breaks the lookup.
const entryFreshness = 30 * 24 * time.Hour

var errProvidersUnavailable = errors.New("dictionary: providers unavailable")

// resolve is the shared cache/store/provider path for lookup and
// related. It returns the entries and whether they are persisted
// (safe to cache). A real miss from every provider is (nil, true,
// nil); every provider failing is errProvidersUnavailable, never a
// fake 404 (D2-P1-09).
func (s *Service) resolve(ctx context.Context, wordDisplay, wordKey, language string, providers []provider, providerFilter string) ([]Entry, bool, error) {
	entries, err := s.store.ByWord(ctx, wordKey, language, providerFilter)
	if err != nil {
		return nil, false, err
	}
	if len(entries) > 0 {
		fresh := true
		for _, e := range entries {
			if e.UpdatedAt.IsZero() || time.Since(e.UpdatedAt) > entryFreshness {
				fresh = false
			}
		}
		if fresh || len(providers) == 0 {
			return entries, true, nil
		}
		// Stale: try a live refresh below; on any failure the stale
		// entries are served instead of an error.
	}
	fetchCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	misses := 0
	for _, p := range providers {
		fetched, lookupErr := p.Lookup(fetchCtx, wordDisplay, language)
		if lookupErr != nil {
			if errors.Is(lookupErr, errProviderNotFound) {
				misses++
			} else {
				log.Printf("dictionary: provider %s failed for language %s", p.Name(), language)
			}
			continue
		}
		now := nowUTC()
		batch := make(map[string]Entry, len(fetched))
		clean := make([]Entry, 0, len(fetched))
		for _, e := range fetched {
			e = sanitizeEntry(e)
			if len(e.Definitions) == 0 {
				continue
			}
			e.UpdatedAt = now
			batch[e.ID] = e
			clean = append(clean, e)
		}
		if len(clean) == 0 {
			misses++
			continue
		}
		changed, upsertErr := s.store.UpsertAll(ctx, batch)
		if len(changed) > 0 && (s.agent != nil || s.publish != nil) {
			if data, marshalErr := json.Marshal(changed); marshalErr == nil {
				emit := func() error {
					if s.agent != nil {
						return s.agent.emit(ctx, "events.dictionary.updated", data)
					}
					return s.publish("events.dictionary.updated", data)
				}
				if emitErr := emit(); emitErr != nil {
					log.Printf("dictionary: event outbox relay failed for language %s", language)
				}
			}
		}
		if upsertErr != nil {
			// Served but not persisted: the caller must not cache it
			// as if stored (D2-P2-24). No word in the log.
			log.Printf("dictionary: upsert failed for language %s", language)
			return clean, false, nil
		}
		return clean, true, nil
	}
	if len(entries) > 0 {
		return entries, true, nil // stale fallback
	}
	if len(providers) > 0 && misses < len(providers) {
		return nil, false, errProvidersUnavailable
	}
	return nil, true, nil
}

// lookupCacheKey is a hash scoped to the credential owner/key, so
// the word never appears in a Redis key and one project can never
// read another project's cached entry (D2-P2-22).
func lookupCacheKey(owner, keyID, kind, wordKey, language, provider string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{owner, keyID, kind, language, wordKey, provider}, "\x1f")))
	return "dictionary:" + kind + ":" + hex.EncodeToString(sum[:])
}

func cacheIdentity(ctx context.Context) (string, string) {
	return traffic.OwnerFromContext(ctx)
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

	owner, keyID := cacheIdentity(ctx)
	cacheKey := lookupCacheKey(owner, keyID, "lookup", wordKey, language, providerFilter)
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			if out, ok := sanitizeCachedLookup(cached); ok {
				return out, nil
			}
		}
	}

	negKey := lookupCacheKey(owner, keyID, "negative", wordKey, language, providerFilter)
	if s.cache != nil {
		if _, cacheErr := s.cache.Get(ctx, negKey).Bytes(); cacheErr == nil {
			return nil, fmt.Errorf("%w: no %q definition found for %q", core.ErrNotFound, language, wordDisplay)
		}
	}
	entries, persisted, err := s.resolve(ctx, wordDisplay, wordKey, language, providers, providerFilter)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		// Confirmed miss only: provider-unavailable above is never
		// negative-cached (D2-P2-12).
		if s.cache != nil {
			s.cache.Set(ctx, negKey, []byte("1"), negativeCacheTTL)
		}
		return nil, fmt.Errorf("%w: no %q definition found for %q", core.ErrNotFound, language, wordDisplay)
	}

	out, err := json.Marshal(map[string]any{"word": wordDisplay, "language": language, "count": len(entries), "entries": entries})
	if err != nil {
		return nil, err
	}
	if s.cache != nil && persisted {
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

	owner, keyID := cacheIdentity(ctx)
	cacheKey := lookupCacheKey(owner, keyID, "related", wordKey, language, providerFilter)
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			if out, ok := sanitizeCachedRelated(cached, language); ok {
				return out, nil
			}
		}
	}

	entries, persisted, err := s.resolve(ctx, wordDisplay, wordKey, language, providers, providerFilter)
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
	if s.cache != nil && persisted {
		s.cache.Set(ctx, cacheKey, out, cacheTTL)
	}
	return out, nil
}

// sanitizeCachedLookup re-validates cached entries on read.
func sanitizeCachedLookup(cached []byte) ([]byte, bool) {
	var payload struct {
		Word     string  `json:"word"`
		Language string  `json:"language"`
		Entries  []Entry `json:"entries"`
	}
	if err := json.Unmarshal(cached, &payload); err != nil || payload.Entries == nil {
		return nil, false
	}
	for i := range payload.Entries {
		payload.Entries[i] = sanitizeEntry(payload.Entries[i])
	}
	out, err := json.Marshal(map[string]any{"word": sanitizePlainText(payload.Word), "language": strings.ToLower(strings.TrimSpace(payload.Language)), "count": len(payload.Entries), "entries": payload.Entries})
	if err != nil {
		return nil, false
	}
	return out, true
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
	if body.Skip > 10000 {
		return nil, fmt.Errorf("%w: skip exceeds maximum 10000", core.ErrBadRequest)
	}
	if len([]rune(query)) > 200 {
		return nil, fmt.Errorf("%w: q exceeds maximum 200 characters", core.ErrBadRequest)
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

	owner, keyID := cacheIdentity(ctx)
	cacheKey := lookupCacheKey(owner, keyID, "search", strings.ToLower(query), strconv.Itoa(limit), strconv.Itoa(skip))
	if s.cache != nil {
		if cached, cacheErr := s.cache.Get(ctx, cacheKey).Bytes(); cacheErr == nil {
			if out, ok := sanitizeCachedSearch(cached, limit, skip); ok {
				return out, nil
			}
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

// sanitizeCachedRelated re-validates a cached related payload
// against the request that asked for it: a poisoned cache entry
// whose language differs from the validated request language is
// rejected whole, never echoed (DICTIONARY-06 round-2 amendment).
func sanitizeCachedRelated(cached []byte, language string) ([]byte, bool) {
	var payload struct {
		Word     string   `json:"word"`
		Language string   `json:"language"`
		Related  []string `json:"related"`
	}
	if err := json.Unmarshal(cached, &payload); err != nil || payload.Related == nil {
		return nil, false
	}
	if strings.ToLower(strings.TrimSpace(payload.Language)) != language {
		return nil, false
	}
	related := sanitizeList(payload.Related, maxRelated)
	out, err := json.Marshal(map[string]any{"word": sanitizePlainText(payload.Word), "language": language, "related": related})
	return out, err == nil
}

// sanitizeCachedSearch re-validates limit/skip against the
// validated request values: a negative or over-cap limit/skip in
// a poisoned cache is rejected, never echoed.
func sanitizeCachedSearch(cached []byte, limit, skip int) ([]byte, bool) {
	var payload struct {
		Query string   `json:"query"`
		Limit int      `json:"limit"`
		Skip  int      `json:"skip"`
		Words []string `json:"words"`
	}
	if err := json.Unmarshal(cached, &payload); err != nil || payload.Words == nil {
		return nil, false
	}
	if payload.Limit != limit || payload.Skip != skip ||
		payload.Limit < 0 || payload.Limit > maxSearchHits ||
		payload.Skip < 0 || payload.Skip > 10000 {
		return nil, false
	}
	words := sanitizeList(payload.Words, maxSearchHits)
	out, err := json.Marshal(map[string]any{"query": sanitizePlainText(payload.Query), "count": len(words), "limit": limit, "skip": skip, "words": words})
	return out, err == nil
}
