package translation

import (
	"context"
	"net/http"
	"testing"
	"time"
)

// Known-host rule: google/deepl bases on an unknown https host are
// treated as not configured, so text and key never go there.
func TestKnownHostBaseURLs(t *testing.T) {
	g := newGoogleTranslateClient(http.DefaultClient, time.Second, 0, "https://evil.example.com/v2", "key")
	if g.baseURL != "" {
		t.Fatalf("google unknown host accepted: %s", g.baseURL)
	}
	if _, err := g.Translate(context.Background(), "hello", "en", "fa"); err != errProviderNotConfigured {
		t.Fatalf("google unknown host must fail closed, got %v", err)
	}
	d := newDeepLClient(http.DefaultClient, time.Second, 0, "https://evil.example.com/v2", "free", "key")
	if d.baseURL != "" {
		t.Fatalf("deepl unknown host accepted: %s", d.baseURL)
	}
	if newGoogleTranslateClient(http.DefaultClient, time.Second, 0, "", "key").baseURL == "" {
		t.Fatal("google default known host rejected")
	}
	if newDeepLClient(http.DefaultClient, time.Second, 0, "", "pro", "key").baseURL != "https://api.deepl.com/v2" {
		t.Fatal("deepl pro known host rejected")
	}
	if validatedKnownHostBaseURL("http://translation.googleapis.com", "translation.googleapis.com") != "" {
		t.Fatal("http known host must be rejected")
	}
}

func TestRetryAfterParsing(t *testing.T) {
	if parseRetryAfter("2") != 2*time.Second || parseRetryAfter("junk") != 0 || parseRetryAfter("-1") != 0 {
		t.Fatal("Retry-After parsing wrong")
	}
}

func TestCacheKeyEndpointIdentity(t *testing.T) {
	secret := []byte("secret-at-least-32-characters-long!!")
	a := cacheKey(secret, "project-a", "key-1", "hello", "en", "fa", "libretranslate@one.example.com")
	b := cacheKey(secret, "project-a", "key-1", "hello", "en", "fa", "libretranslate@two.example.com")
	c := cacheKey(secret, "project-b", "key-1", "hello", "en", "fa", "libretranslate@one.example.com")
	if a == b || a == c {
		t.Fatal("cache key must separate endpoint and owner")
	}
}
