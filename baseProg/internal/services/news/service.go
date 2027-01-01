package news

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	urlpkg "net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// flexInt decodes a JSON number or a numeric string as an int — HTTP GET
// requests fold query params into the request body as strings (see
// httpapi.buildRequest), while NATS/direct JSON callers naturally send a
// real number; this accepts either so "?limit=3" and {"limit":3} both work.
type flexInt int

func (n *flexInt) UnmarshalJSON(b []byte) error {
	s := string(b)
	if len(s) >= 2 && s[0] == '"' {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return fmt.Errorf("flexInt: %q is not a number", s)
		}
		s = unq
	}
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
	platformconfig.NewsConfig
	Redis   *redis.Client
	Mongo   *mongo.Database
	Publish Publisher
}

// cacheTTL is how long a `latest` response stays cached in Redis. Short on
// purpose — this is a read-load shock absorber for a collection that only
// changes once per NEWS_FETCH_INTERVAL, not a source of truth.
const cacheTTL = 10 * time.Second

type Service struct {
	store *Store
	agent *fetchAgent
	cache *redis.Client // nil disables caching — see newCacheClient
	// retention is nil when image expiry is disabled (NEWS_MEDIA_RETENTION_DAYS=0).
	retention *mediaRetentionAgent
}

func New(cfg Config) *Service {
	if cfg.Mongo == nil {
		log.Fatalf("news: mongo unavailable — the store depends on it, cannot start")
	}
	ctx := context.Background()
	coll := cfg.Mongo.Collection("articles")
	store, err := NewStore(ctx, coll)
	if err != nil {
		log.Fatalf("news: store init: %v", err)
	}

	safeClient := newSafeHTTPClient(safeHTTPConfig{Timeout: cfg.Timeout, UserAgent: cfg.UserAgent})
	fetcher, media := buildFetcher(cfg, safeClient)

	svc := &Service{
		store: store,
		agent: &fetchAgent{client: fetcher, store: store, interval: cfg.FetchInterval, timeout: cfg.CycleTimeout, publish: cfg.Publish},
		cache: cfg.Redis,
	}
	// Article retention always runs (bounded storage, NEWS-15);
	// media retention additionally when images are stored.
	svc.retention = &mediaRetentionAgent{articles: newArticleRetention(coll, cfg.ArticleRetentionDays), redis: cfg.Redis}
	if media != nil && cfg.MediaRetentionDays > 0 {
		svc.retention.retention = newMediaRetention(media, coll, cfg.MediaRetentionDays)
	}
	return svc
}

// buildFetcher picks the article source. The catalog fetcher (with image
// storage) is used when at least one configured provider is usable; every
// other case falls back to Hacker News, which stores no images (media is nil).
func buildFetcher(cfg Config, safeClient *safeHTTPClient) (articleFetcher, *mediaStore) {
	hn := func() (articleFetcher, *mediaStore) {
		limit := cfg.MaxItemsPerFeed
		if limit <= 0 || limit > 100 {
			limit = 30
		}
		return &hnClient{baseURL: cfg.HackerNewsURL, http: safeClient, limit: limit}, nil
	}
	names := providerSet(strings.Join(cfg.Providers, ","))
	if len(names) == 1 && names["hackernews"] {
		return hn()
	}
	feeds, err := loadFeedCatalog(cfg.FeedsFile)
	if err != nil {
		log.Printf("news: %v; falling back to Hacker News", err)
		return hn()
	}
	providers := buildProviders(cfg, safeClient, feeds, names)
	if len(providers) == 0 {
		log.Printf("news: no enabled providers selected; falling back to Hacker News")
		return hn()
	}
	media := newMediaStore(cfg.Mongo, safeClient, mediaOptions{MaxSide: cfg.MediaMaxSide, JPEGQuality: cfg.MediaJPEGQuality})
	return &catalogFetcher{providers: providers, extractor: newExtractor(safeClient, cfg.UserAgent, cfg.HostDelay), media: media, concurrency: cfg.FetchConcurrency, providerTimeout: cfg.Timeout}, media
}

func buildProviders(cfg Config, safeClient *safeHTTPClient, feeds []FeedConfig, names map[string]bool) []DiscoveryProvider {
	providers := make([]DiscoveryProvider, 0, len(feeds))
	limit := cfg.MaxItemsPerFeed
	keyEnvByProvider := map[string]string{"guardian": cfg.GuardianAPIKeyEnv, "newsapi": cfg.NewsAPIKeyEnv, "eventregistry": cfg.EventRegistryAPIKeyEnv}
	for _, feed := range feeds {
		kind := strings.ToLower(feed.Provider)
		if !feed.Enabled || !names[kind] {
			continue
		}
		switch kind {
		case "google":
			providers = append(providers, &googleNewsProvider{rssProvider: &rssProvider{feed: feed, http: safeClient, limit: limit}})
		case "rss":
			providers = append(providers, &rssProvider{feed: feed, http: safeClient, limit: limit})
		case "gdelt":
			providers = append(providers, &gdeltProvider{feed: feed, http: safeClient, limit: limit})
		case "guardian", "newsapi", "eventregistry":
			keyName := keyEnvByProvider[kind]
			key := os.Getenv(keyName)
			if key == "" {
				log.Printf("news: provider %s enabled but %s is empty; skipping", feed.ID, keyName)
				continue
			}
			providers = append(providers, &licensedProvider{feed: feed, http: safeClient, apiKey: key, kind: kind, limit: limit})
		}
	}
	return providers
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

func (s *Service) Name() string    { return "news" }
func (s *Service) Version() string { return "v1" }

func (s *Service) Agents() []core.Agent {
	if s.retention == nil {
		return []core.Agent{s.agent}
	}
	return []core.Agent{s.agent, s.retention}
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "latest", Handler: s.latest},
		{Name: "item", Handler: s.item},
		{Name: "search", Handler: s.search},
	}
}

// latest returns the most recent articles: {"limit": N} (optional, default
// 100). HTTP GET requests fold query params into the body as strings (see
// httpapi.buildRequest), so Limit must accept "3" as well as 3 — flexInt
// below handles both.
//
// Cached in Redis for cacheTTL, keyed by limit: this endpoint runs a Mongo
// Find+sort+limit on every call, and articles only actually change once
// per NEWS_FETCH_INTERVAL (a minute, by default) — caching the serialized
// response cuts repeated reads down to a Redis GET instead of hitting
// Mongo every time. A nil cache (Redis unavailable) just means every call
// falls through to Mongo, same as before this existed.
func (s *Service) latest(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Language   string    `json:"language"`
		Country    string    `json:"country"`
		Publisher  string    `json:"publisher"`
		Limit      flexInt   `json:"limit"`
		HasContent *flexBool `json:"has_content"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit < 0 {
		return nil, fmt.Errorf("%w: limit must not be negative", core.ErrBadRequest)
	}
	if body.Limit > 200 {
		body.Limit = 200
	}

	filter := SearchFilter{Language: strings.TrimSpace(body.Language), Country: strings.TrimSpace(body.Country), Publisher: strings.TrimSpace(body.Publisher), Limit: int(body.Limit)}
	if body.HasContent != nil {
		v := bool(*body.HasContent)
		filter.HasContent = &v
	}
	cacheKey := latestCacheKey(filter)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, cacheKey).Bytes(); err == nil {
			if out, ok := sanitizeCachedSummaries(cached); ok {
				return out, nil
			}
		}
	}

	articles, err := s.store.Summaries(ctx, filter)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(map[string]any{"count": len(articles), "articles": articles})
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		s.cache.Set(ctx, cacheKey, out, cacheTTL)
	}
	return out, nil
}

func hashCacheKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func latestCacheKey(f SearchFilter) string {
	if f.Language == "" && f.Country == "" && f.Publisher == "" && f.HasContent == nil {
		return fmt.Sprintf("news:latest:%d", f.Limit)
	}
	v := urlpkg.Values{}
	v.Set("language", f.Language)
	v.Set("country", f.Country)
	v.Set("publisher", f.Publisher)
	v.Set("limit", strconv.Itoa(f.Limit))
	if f.HasContent != nil {
		v.Set("has_content", strconv.FormatBool(*f.HasContent))
	}
	return "news:latest:" + hashCacheKey(v.Encode())
}

type searchRequest struct {
	Query      string    `json:"q"`
	Language   string    `json:"language"`
	Country    string    `json:"country"`
	Publisher  string    `json:"publisher"`
	Status     string    `json:"status"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	Limit      flexInt   `json:"limit"`
	Skip       flexInt   `json:"skip"`
	HasContent *flexBool `json:"has_content"`
}

func (r searchRequest) filter() SearchFilter {
	f := SearchFilter{
		Query: strings.TrimSpace(r.Query), Language: strings.TrimSpace(r.Language),
		Country: strings.TrimSpace(r.Country), Publisher: strings.TrimSpace(r.Publisher),
		Status: strings.TrimSpace(r.Status), From: strings.TrimSpace(r.From), To: strings.TrimSpace(r.To),
		Limit: int(r.Limit), Skip: int(r.Skip),
	}
	if r.HasContent != nil {
		v := bool(*r.HasContent)
		f.HasContent = &v
	}
	return f
}

func searchCacheKey(f SearchFilter) string {
	v := urlpkg.Values{}
	v.Set("q", f.Query)
	v.Set("language", f.Language)
	v.Set("country", f.Country)
	v.Set("publisher", f.Publisher)
	v.Set("status", f.Status)
	v.Set("from", f.From)
	v.Set("to", f.To)
	v.Set("limit", strconv.Itoa(f.Limit))
	v.Set("skip", strconv.Itoa(f.Skip))
	if f.HasContent != nil {
		v.Set("has_content", strconv.FormatBool(*f.HasContent))
	}
	return "news:search:" + hashCacheKey(v.Encode())
}

// sanitizeCachedSummaries re-enforces the license matrix on a cached
// latest/search response before serving it (NEWS-22: every read). A
// malformed or legacy cache value is a miss, never served raw.
func sanitizeCachedSummaries(cached []byte) ([]byte, bool) {
	var payload struct {
		Articles []ArticleSummary `json:"articles"`
	}
	if err := json.Unmarshal(cached, &payload); err != nil || payload.Articles == nil {
		return nil, false
	}
	for i := range payload.Articles {
		payload.Articles[i] = enforceSummary(payload.Articles[i])
	}
	out, err := json.Marshal(map[string]any{"count": len(payload.Articles), "articles": payload.Articles})
	if err != nil {
		return nil, false
	}
	return out, true
}

// search queries only the local MongoDB article archive. Providers are used by
// background agents and are deliberately absent from this request path.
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
	if body.Limit > 200 {
		body.Limit = 200
	}
	if body.Skip > 10000 {
		return nil, fmt.Errorf("%w: skip exceeds maximum 10000", core.ErrBadRequest)
	}
	if len([]rune(body.Query)) > 200 {
		return nil, fmt.Errorf("%w: q exceeds maximum 200 characters", core.ErrBadRequest)
	}
	switch strings.TrimSpace(body.Status) {
	case "", ExtractionMetadataOnly, ExtractionExtracted, ExtractionRobotsDenied, ExtractionUnsupported, ExtractionFailed, ExtractionPaywalled:
	default:
		return nil, fmt.Errorf("%w: unknown status", core.ErrBadRequest)
	}
	for _, d := range []string{body.From, body.To} {
		if d != "" {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				if _, err := time.Parse("2006-01-02 15:04:05", d); err != nil {
					return nil, fmt.Errorf("%w: from/to must be YYYY-MM-DD or YYYY-MM-DD HH:MM:SS", core.ErrBadRequest)
				}
			}
		}
	}
	f := body.filter()
	key := searchCacheKey(f)
	if s.cache != nil {
		if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
			if out, ok := sanitizeCachedSummaries(cached); ok {
				return out, nil
			}
		}
	}
	articles, err := s.store.Search(ctx, f)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(map[string]any{"count": len(articles), "articles": articles})
	if err != nil {
		return nil, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, key, out, cacheTTL)
	}
	return out, nil
}

// item returns a single article by ID: {"id": "12345"}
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
	a, ok, err := s.store.Get(ctx, body.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	a = enforceLicense(a)
	if a.ContentText != "" {
		a.ContentHTML = contentHTMLFromText(a.ContentText)
	}
	return json.Marshal(a)
}
