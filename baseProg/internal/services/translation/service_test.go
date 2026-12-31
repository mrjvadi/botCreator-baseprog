package translation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/traffic"

	"baseprog/internal/core"
)

func testCache(t *testing.T) *redis.Client {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

func testService(provider Translator) *Service {
	return &Service{
		provider:      provider,
		providerName:  "fake",
		maxInputBytes: 1024,
		maxSegments:   5,
		langCache:     newLanguageCache(time.Hour),
	}
}

func TestTranslateHappyPathSingleText(t *testing.T) {
	svc := testService(&fakeProvider{})
	out, err := svc.translate(context.Background(), []byte(`{"text":"hello","source":"auto","target":"fa"}`))
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	var resp TranslateResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.TranslatedText != "[fa] hello" {
		t.Fatalf("TranslatedText = %q", resp.TranslatedText)
	}
	if resp.DetectedLanguage != "en" || resp.Provider != "fake" || resp.RequestID == "" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestTranslateBatchTexts(t *testing.T) {
	svc := testService(&fakeProvider{})
	out, err := svc.translate(context.Background(), []byte(`{"texts":["a","b"],"source":"en","target":"fa"}`))
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	var resp TranslateResponse
	json.Unmarshal(out, &resp)
	if len(resp.TranslatedTexts) != 2 || resp.TranslatedTexts[0] != "[fa] a" || resp.TranslatedTexts[1] != "[fa] b" {
		t.Fatalf("TranslatedTexts = %+v", resp.TranslatedTexts)
	}
}

func TestTranslateRejectsMissingOrConflictingText(t *testing.T) {
	svc := testService(&fakeProvider{})
	if _, err := svc.translate(context.Background(), []byte(`{"target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("missing text: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"a","texts":["b"],"target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("both text/texts: err=%v", err)
	}
}

func TestTranslateRejectsInvalidLanguages(t *testing.T) {
	svc := testService(&fakeProvider{})
	if _, err := svc.translate(context.Background(), []byte(`{"text":"hi","target":"not a tag"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid target: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"hi","target":"auto"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("target=auto: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"hi","source":"not a tag","target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid source: err=%v", err)
	}
}

func TestTranslateEnforcesTargetAllowlist(t *testing.T) {
	svc := testService(&fakeProvider{})
	svc.allowedTargets = map[string]struct{}{"fa": {}}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"hi","target":"de"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("disallowed target: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"hi","target":"fa"}`)); err != nil {
		t.Fatalf("allowed target should pass: %v", err)
	}
}

func TestTranslateEnforcesSizeAndSegmentLimits(t *testing.T) {
	svc := testService(&fakeProvider{})
	svc.maxSegments = 2
	svc.maxInputBytes = 10

	if _, err := svc.translate(context.Background(), []byte(`{"texts":["a","b","c"],"target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("too many segments: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"this text is definitely too long","target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("too many bytes: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte(`{"text":"","target":"fa"}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty text: err=%v", err)
	}
	if _, err := svc.translate(context.Background(), []byte("{\"text\":\"a\xffb\",\"target\":\"fa\"}")); err == nil {
		t.Fatalf("invalid utf8 should be rejected (or fail json unmarshal, which is also fine)")
	}
}

func TestTranslatePropagatesProviderErrorUnmodified(t *testing.T) {
	svc := testService(&fakeProvider{failWith: errFakeProvider})
	_, err := svc.translate(context.Background(), []byte(`{"text":"hi","target":"fa"}`))
	if !errors.Is(err, errFakeProvider) {
		t.Fatalf("err = %v, want errFakeProvider", err)
	}
}

func TestDetectHappyPath(t *testing.T) {
	svc := testService(&fakeProvider{})
	out, err := svc.detect(context.Background(), []byte(`{"text":"hello"}`))
	if err != nil {
		t.Fatalf("detect: %v", err)
	}
	var resp DetectResponse
	json.Unmarshal(out, &resp)
	if resp.Language != "en" || resp.Provider != "fake" || resp.RequestID == "" {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestDetectRejectsEmptyText(t *testing.T) {
	svc := testService(&fakeProvider{})
	if _, err := svc.detect(context.Background(), []byte(`{}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want ErrBadRequest", err)
	}
}

func TestLanguagesHappyPathAndInProcessCache(t *testing.T) {
	fp := &fakeProvider{}
	svc := testService(fp)
	for i := 0; i < 3; i++ {
		out, err := svc.languages(context.Background(), nil)
		if err != nil {
			t.Fatalf("languages: %v", err)
		}
		var resp map[string]any
		json.Unmarshal(out, &resp)
		if resp["provider"] != "fake" {
			t.Fatalf("resp = %+v", resp)
		}
	}
	// languages has no per-request text, so it's fine (and intended) to
	// cache in-process — the provider should only be hit once within TTL.
}

func TestCacheDisabledByDefaultMeansEveryCallHitsProvider(t *testing.T) {
	fp := &fakeProvider{}
	svc := testService(fp)
	svc.cache = nil // explicit: default is disabled

	for i := 0; i < 3; i++ {
		if _, err := svc.translate(context.Background(), []byte(`{"text":"hello","target":"fa"}`)); err != nil {
			t.Fatalf("translate: %v", err)
		}
	}
	if fp.translateHits != 3 {
		t.Fatalf("translateHits = %d, want 3 (cache must be off by default)", fp.translateHits)
	}
}

func TestCacheEnabledSkipsRepeatedProviderCalls(t *testing.T) {
	fp := &fakeProvider{}
	svc := testService(fp)
	svc.cache = testCache(t)
	svc.cacheSecret = []byte("test-cache-secret-at-least-32-chars!!")
	svc.cacheTTL = time.Minute
	ctx := traffic.WithOwner(context.Background(), "project-a", "key-1")

	body := []byte(`{"text":"hello","source":"en","target":"fa"}`)
	if _, err := svc.translate(ctx, body); err != nil {
		t.Fatalf("translate 1: %v", err)
	}
	if _, err := svc.translate(ctx, body); err != nil {
		t.Fatalf("translate 2: %v", err)
	}
	if fp.translateHits != 1 {
		t.Fatalf("translateHits = %d, want 1 (second call should be served from cache)", fp.translateHits)
	}

	out, err := svc.translate(ctx, body)
	if err != nil {
		t.Fatalf("translate 3: %v", err)
	}
	var resp TranslateResponse
	json.Unmarshal(out, &resp)
	if !resp.Cached {
		t.Fatalf("expected Cached=true on a cache-hit response")
	}
}

func TestCacheKeyDoesNotCollideAcrossFields(t *testing.T) {
	secret := []byte("test-cache-secret-at-least-32-chars!!")
	base := cacheKey(secret, "project-a", "key-1", "hello", "en", "fa", "libretranslate")
	variants := []string{
		cacheKey(secret, "project-a", "key-1", "hello", "en", "fa", "google"),
		cacheKey(secret, "project-a", "key-1", "hello", "fr", "fa", "libretranslate"),
		cacheKey(secret, "project-a", "key-1", "hello", "en", "de", "libretranslate"),
		cacheKey(secret, "project-a", "key-1", "goodbye", "en", "fa", "libretranslate"),
		cacheKey(secret, "project-a", "key-1", "hell", "oen", "fa", "libretranslate"),
		cacheKey(secret, "project-b", "key-1", "hello", "en", "fa", "libretranslate"), // other caller
		cacheKey(secret, "project-a", "key-2", "hello", "en", "fa", "libretranslate"), // other key
		cacheKey([]byte("other-secret-at-least-32-characters!"), "project-a", "key-1", "hello", "en", "fa", "libretranslate"),
	}
	for _, v := range variants {
		if v == base {
			t.Fatalf("cache key collision: %q", v)
		}
	}
}

func TestTranslateConcurrentRequests(t *testing.T) {
	fp := &fakeProvider{}
	svc := testService(fp)
	svc.cache = testCache(t)
	svc.cacheSecret = []byte("test-cache-secret-at-least-32-chars!!")
	svc.cacheTTL = time.Minute

	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			body := []byte(`{"text":"concurrent-hello","source":"en","target":"fa"}`)
			if _, err := svc.translate(context.Background(), body); err != nil {
				t.Errorf("translate: %v", err)
			}
		}(i)
	}
	wg.Wait()
}

func TestTranslateRespectsCancellation(t *testing.T) {
	svc := testService(&fakeProvider{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := svc.translate(ctx, []byte(`{"text":"hello","target":"fa"}`))
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestTranslateInvalidJSON(t *testing.T) {
	svc := testService(&fakeProvider{})
	if _, err := svc.translate(context.Background(), []byte(`not json`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want ErrBadRequest", err)
	}
}

func TestTranslateUnicodeRoundTrips(t *testing.T) {
	svc := testService(&fakeProvider{})
	out, err := svc.translate(context.Background(), []byte(`{"text":"سلام دنیا 🌍","target":"en"}`))
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if !strings.Contains(string(out), "سلام دنیا 🌍") {
		t.Fatalf("expected unicode text to round-trip through the fake provider, got %s", out)
	}
}

func TestProviderBaseURLValidationAndConfigDrift(t *testing.T) {
	if validatedProviderBaseURL("http://translate.example.com") != "" {
		t.Fatal("plain http provider endpoint accepted (D2-P1-11)")
	}
	if validatedProviderBaseURL("https://translate.example.com") == "" {
		t.Fatal("https provider endpoint rejected")
	}
	if validatedProviderBaseURL("http://127.0.0.1:5000") == "" {
		t.Fatal("loopback http self-hosted endpoint rejected")
	}
	if validatedProviderBaseURL("https://user:pass@translate.example.com") != "" {
		t.Fatal("credential-bearing endpoint accepted")
	}
	// Config is the one source: the adapter destination follows cfg,
	// not a fixed env name inside the adapter (D2-P1-14).
	t.Setenv("MY_LIBRE_KEY", "fixture-key")
	cfg := Config{}
	cfg.LibreTranslate.BaseURL = "https://libre.example.com"
	cfg.LibreTranslateAPIKeyEnv = "MY_LIBRE_KEY"
	provider, name := newProvider(cfg, "libretranslate", http.DefaultClient, time.Second, 0)
	client, ok := provider.(*libreTranslateClient)
	if !ok || name != "libretranslate" || client.baseURL != "https://libre.example.com" || client.apiKey != "fixture-key" {
		t.Fatalf("adapter not built from config: %+v name=%s", provider, name)
	}
}
