package translation

import (
	"baseprog/internal/platform/svcx"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/traffic"
)

// Publisher lets the service announce events (e.g. on NATS). Declared for
// registration uniformity with every other service in this repo — but per
// the plan's privacy contract ("publish no text events by default") it is
// never actually called: this service publishes nothing.
type Publisher = svcx.Publisher

// Config combines this service's own typed settings with the runtime
// handles main.go builds once and injects (see currency's Config for
// the convention this follows). No Mongo field — this service persists
// nothing by design. Provider API keys stay env-only (see google.go/
// deepl.go/libretranslate.go's own env.String calls) — secrets never
// flow through the YAML config layer, only a *_api_key_env reference to
// where they live, per ARCHITECTURE.md.
type Config struct {
	platformconfig.TranslationConfig
	Redis   *redis.Client
	Publish Publisher
}

// Service is a privacy-aware translation/detection front for a single
// configured Translator adapter. It holds no MongoDB store and persists
// nothing by default — see the plan's "no default persistence" scope.
type Service struct {
	provider       Translator
	providerName   string
	providerHost   string        // known endpoint host; part of cache identity
	cache          *redis.Client // nil unless opt-in + HMAC secret; see New
	cacheSecret    []byte
	cacheTTL       time.Duration
	maxInputBytes  int
	maxSegments    int
	allowedTargets map[string]struct{} // empty/nil = no additional restriction beyond tag validity
	langCache      *languageCache
}

func New(cfg Config) *Service {
	providerName := strings.ToLower(strings.TrimSpace(cfg.Provider))
	timeout := cfg.Timeout
	// Retry.MaxAttempts is total attempts (TRANSLATION-12); the
	// provider client counts retries after the first attempt.
	retries := cfg.Retry.MaxAttempts - 1
	if retries < 0 {
		retries = 0
	}
	// A redirect must never carry the text or key to another host
	// (D2-P2-26): same-host redirects only, bounded.
	httpClient := &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("translation: too many redirects")
		}
		if !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			return fmt.Errorf("translation: cross-host redirect refused")
		}
		return nil
	}}

	// One config source (D2-P1-14): adapters are built only from cfg —
	// base URLs and tier from YAML/env-overridden config, keys read
	// once here from the env var the config names. Adapters never read
	// env themselves, so changing config really changes the destination.
	provider, resolvedName := newProvider(cfg, providerName, httpClient, timeout, retries)

	svc := &Service{
		provider:       provider,
		providerName:   resolvedName,
		providerHost:   providerEndpointHost(cfg, resolvedName),
		maxInputBytes:  cfg.MaxInputBytes,
		maxSegments:    cfg.MaxSegments,
		allowedTargets: parseAllowlist(strings.Join(cfg.TargetAllowlist, ",")),
		cacheTTL:       cfg.Cache.TTL,
		langCache:      newLanguageCache(cfg.LanguagesTTL),
	}

	// Caching is opt-in only and additionally requires the server HMAC
	// secret (D2-P1-15): without a >=32 character secret the cache
	// stays off even when TRANSLATION_CACHE_SENSITIVE=false, and at
	// request time it is scoped to the credential owner/key.
	if cfg.Cache.Enabled && cfg.Redis != nil {
		secret := os.Getenv(cfg.CacheHMACKeyEnv)
		if len(secret) >= 32 {
			svc.cache = cfg.Redis
			svc.cacheSecret = []byte(secret)
			log.Printf("translation: cache enabled (HMAC key, per-caller scope, TTL %s)", svc.cacheTTL)
		} else {
			log.Printf("translation: cache requested but %s is missing/short; cache stays off", cfg.CacheHMACKeyEnv)
		}
	}

	_ = cfg.Publish
	return svc
}

func newProvider(cfg Config, name string, httpClient *http.Client, timeout time.Duration, retries int) (Translator, string) {
	switch name {
	case "google":
		return newGoogleTranslateClient(httpClient, timeout, retries, cfg.Google.BaseURL, os.Getenv(cfg.GoogleAPIKeyEnv)), "google"
	case "deepl":
		return newDeepLClient(httpClient, timeout, retries, cfg.DeepL.BaseURL, cfg.DeepLTier, os.Getenv(cfg.DeepLAPIKeyEnv)), "deepl"
	case "libretranslate", "":
		return newLibreTranslateClient(httpClient, timeout, retries, cfg.LibreTranslate.BaseURL, os.Getenv(cfg.LibreTranslateAPIKeyEnv)), "libretranslate"
	default:
		log.Printf("translation: unknown TRANSLATION_PROVIDER %q — falling back to libretranslate", name)
		return newLibreTranslateClient(httpClient, timeout, retries, cfg.LibreTranslate.BaseURL, os.Getenv(cfg.LibreTranslateAPIKeyEnv)), "libretranslate"
	}
}

// providerEndpointHost returns the configured endpoint host for cache
// identity (never the key or full URL).
func providerEndpointHost(cfg Config, name string) string {
	raw := ""
	switch name {
	case "google":
		raw = cfg.Google.BaseURL
	case "deepl":
		raw = cfg.DeepL.BaseURL
	default:
		raw = cfg.LibreTranslate.BaseURL
	}
	if u, err := url.Parse(strings.TrimSpace(raw)); err == nil {
		return strings.ToLower(u.Hostname())
	}
	return ""
}

func parseAllowlist(raw string) map[string]struct{} {
	out := make(map[string]struct{})
	for _, tag := range strings.Split(raw, ",") {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag != "" {
			out[tag] = struct{}{}
		}
	}
	return out
}

func (s *Service) Name() string         { return "translation" }
func (s *Service) Version() string      { return "v1" }
func (s *Service) Agents() []core.Agent { return nil }
func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "translate", Handler: s.translate},
		{Name: "detect", Handler: s.detect},
		{Name: "languages", Handler: s.languages},
	}
}

// translate handles {"text"|"texts", "source", "target"}. Validation
// (segment count, size, UTF-8, language tag shape, allowlist) happens
// before any provider call, and every validation error carries only
// sizes/counts — never the text itself (see model.go).
func (s *Service) translate(ctx context.Context, req []byte) ([]byte, error) {
	var body TranslateRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	segments, err := body.segments()
	if err != nil {
		return nil, err
	}
	if err := validateSegments(segments, s.maxSegments, s.maxInputBytes); err != nil {
		return nil, err
	}

	target := strings.ToLower(strings.TrimSpace(body.Target))
	if !validLanguageTag(target) || strings.EqualFold(target, "auto") {
		return nil, fmt.Errorf("%w: invalid or missing target language", core.ErrBadRequest)
	}
	if len(s.allowedTargets) > 0 {
		if _, ok := s.allowedTargets[strings.ToLower(target)]; !ok {
			return nil, fmt.Errorf("%w: target language not allowed", core.ErrBadRequest)
		}
	}
	source := normalizeSource(body.Source)
	if !strings.EqualFold(source, "auto") && !validLanguageTag(source) {
		return nil, fmt.Errorf("%w: invalid source language", core.ErrBadRequest)
	}

	translated := make([]string, len(segments))
	var detected string
	var confidence float64
	allCached := true
	for i, text := range segments {
		result, cached, err := s.translateOne(ctx, text, source, target)
		if err != nil {
			return nil, err
		}
		translated[i] = result.TranslatedText
		if detected == "" && result.DetectedLanguage != "" {
			detected, confidence = result.DetectedLanguage, result.Confidence
		}
		allCached = allCached && cached
	}

	resp := TranslateResponse{
		SourceLanguage: source, TargetLanguage: target,
		DetectedLanguage: detected, Confidence: confidence,
		Provider: s.providerName, RequestID: newRequestID(), Cached: allCached,
	}
	if len(body.Texts) > 0 {
		resp.TranslatedTexts = translated
	} else {
		resp.TranslatedText = translated[0]
	}
	return json.Marshal(resp)
}

// translateOne checks the opt-in cache (if enabled) before calling the
// provider, and populates it afterward. The cache is never consulted or
// written when s.cache is nil (the default) — see New/cache.go.
func (s *Service) translateOne(ctx context.Context, text, source, target string) (TranslateResult, bool, error) {
	owner, keyID := traffic.OwnerFromContext(ctx)
	if s.cache == nil || len(s.cacheSecret) == 0 || owner == traffic.PlatformOwner || keyID == "" {
		// No credential identity: no shared cache entry is read or
		// written (D2-P1-15).
		result, err := s.provider.Translate(ctx, text, source, target)
		return result, false, err
	}
	providerID := s.providerName
	if s.providerHost != "" {
		providerID += "@" + s.providerHost
	}
	key := cacheKey(s.cacheSecret, owner, keyID, text, source, target, providerID)
	if cached, err := s.cache.Get(ctx, key).Bytes(); err == nil {
		var result TranslateResult
		if json.Unmarshal(cached, &result) == nil {
			return result, true, nil
		}
	}
	result, err := s.provider.Translate(ctx, text, source, target)
	if err != nil {
		return TranslateResult{}, false, err
	}
	if data, marshalErr := json.Marshal(result); marshalErr == nil {
		s.cache.Set(ctx, key, data, s.cacheTTL)
	}
	return result, false, nil
}

// detect handles {"text"}: standalone language detection, always from the
// provider — never inferred from a locale or other heuristic.
func (s *Service) detect(ctx context.Context, req []byte) ([]byte, error) {
	var body DetectRequest
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if err := validateSegments([]string{body.Text}, 1, s.maxInputBytes); err != nil {
		return nil, err
	}
	result, err := s.provider.Detect(ctx, body.Text)
	if err != nil {
		return nil, err
	}
	resp := DetectResponse{Language: result.Language, Confidence: result.Confidence, Provider: s.providerName, RequestID: newRequestID()}
	return json.Marshal(resp)
}

// languages lists the provider's supported languages — public metadata,
// not user text, so it is safe to cache in-process (see languageCache)
// independent of the Redis opt-in cache above.
func (s *Service) languages(ctx context.Context, _ []byte) ([]byte, error) {
	langs, err := s.langCache.get(ctx, s.provider)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"provider": s.providerName, "languages": langs})
}

// languageCache holds the provider's language catalog in memory for TTL,
// avoiding a provider round trip on every call to the languages endpoint.
// Safe for concurrent use.
type languageCache struct {
	mu     sync.Mutex
	ttl    time.Duration
	expiry time.Time
	langs  []Language
}

func newLanguageCache(ttl time.Duration) *languageCache { return &languageCache{ttl: ttl} }

func (c *languageCache) get(ctx context.Context, provider Translator) ([]Language, error) {
	// The lock is held across the fetch: concurrent callers share one
	// provider call (no stampede) and every caller gets its own copy.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.langs != nil && time.Now().Before(c.expiry) {
		return append([]Language(nil), c.langs...), nil
	}
	langs, err := provider.Languages(ctx)
	if err != nil {
		return nil, err
	}
	c.langs, c.expiry = append([]Language(nil), langs...), time.Now().Add(c.ttl)
	return append([]Language(nil), langs...), nil
}
