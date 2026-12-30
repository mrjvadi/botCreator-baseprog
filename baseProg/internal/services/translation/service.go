package translation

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

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// Publisher lets the service announce events (e.g. on NATS). Declared for
// registration uniformity with every other service in this repo — but per
// the plan's privacy contract ("publish no text events by default") it is
// never actually called: this service publishes nothing.
type Publisher func(subject string, data []byte)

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
	cache          *redis.Client // nil unless TRANSLATION_CACHE_SENSITIVE=false; see New
	cacheTTL       time.Duration
	maxInputBytes  int
	maxSegments    int
	allowedTargets map[string]struct{} // empty/nil = no additional restriction beyond tag validity
	langCache      *languageCache
}

func New(cfg Config) *Service {
	providerName := strings.ToLower(strings.TrimSpace(cfg.Provider))
	timeout := cfg.Timeout
	retries := cfg.Retry.MaxAttempts
	httpClient := &http.Client{Timeout: timeout}

	provider, resolvedName := newProvider(providerName, httpClient, timeout, retries)

	svc := &Service{
		provider:       provider,
		providerName:   resolvedName,
		maxInputBytes:  cfg.MaxInputBytes,
		maxSegments:    cfg.MaxSegments,
		allowedTargets: parseAllowlist(strings.Join(cfg.TargetAllowlist, ",")),
		cacheTTL:       cfg.Cache.TTL,
		langCache:      newLanguageCache(cfg.LanguagesTTL),
	}

	// Caching is opt-in only: disabled unless the operator explicitly sets
	// TRANSLATION_CACHE_SENSITIVE=false (cfg.Cache.Enabled — an override,
	// not a default; see cache.go's doc comment on why even the hashed key
	// is still sensitive).
	if cfg.Cache.Enabled && cfg.Redis != nil {
		svc.cache = cfg.Redis
		log.Printf("translation: TRANSLATION_CACHE_SENSITIVE=false — caching translation results in Redis for %s (hashed key; do not enable for sensitive workloads)", svc.cacheTTL)
	}

	// cfg.Publish is intentionally unused (see Publisher's doc comment):
	// kept only so registration matches every other service's Config shape.
	_ = cfg.Publish

	return svc
}

// newProvider selects and constructs the Translator adapter named by
// TRANSLATION_PROVIDER. An unrecognized name falls back to libretranslate
// (the default, privacy-preferred provider) with a warning rather than
// failing startup — Google/DeepL are opt-in extras, not load-bearing.
func newProvider(name string, httpClient *http.Client, timeout time.Duration, retries int) (Translator, string) {
	switch name {
	case "google":
		return newGoogleTranslateClient(httpClient, timeout, retries), "google"
	case "deepl":
		return newDeepLClient(httpClient, timeout, retries), "deepl"
	case "libretranslate", "":
		return newLibreTranslateClient(httpClient, timeout, retries), "libretranslate"
	default:
		log.Printf("translation: unknown TRANSLATION_PROVIDER %q — falling back to libretranslate", name)
		return newLibreTranslateClient(httpClient, timeout, retries), "libretranslate"
	}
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

	target := strings.TrimSpace(body.Target)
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
	if s.cache == nil {
		result, err := s.provider.Translate(ctx, text, source, target)
		return result, false, err
	}
	key := cacheKey(text, source, target, s.providerName)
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
	c.mu.Lock()
	if c.langs != nil && time.Now().Before(c.expiry) {
		out := c.langs
		c.mu.Unlock()
		return out, nil
	}
	c.mu.Unlock()

	langs, err := provider.Languages(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.langs, c.expiry = langs, time.Now().Add(c.ttl)
	c.mu.Unlock()
	return langs, nil
}
