package dictionary

import (
	"context"
	"strings"
	"testing"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

func TestWave2ProviderHostSeparation(t *testing.T) {
	if validProviderBaseURLFor("mediawiki", "https://api.dictionaryapi.dev") {
		t.Fatal("mediawiki accepted dictionaryapi host")
	}
	if validProviderBaseURLFor("dictionaryapi", "https://en.wiktionary.org") {
		t.Fatal("dictionaryapi accepted wiktionary host")
	}
	if !validProviderBaseURLFor("mediawiki", "https://en.wiktionary.org") ||
		!validProviderBaseURLFor("dictionaryapi", "https://api.dictionaryapi.dev") ||
		!validProviderBaseURLFor("mediawiki", "http://127.0.0.1:8080") {
		t.Fatal("known hosts / loopback fixture rejected")
	}
}

func TestWave2AttributionAndCacheSanitize(t *testing.T) {
	e := sanitizeEntry(Entry{
		Word: "cat", Attribution: "Wiktionary https://evil.example/steal (CC BY-SA)",
		SourceURL: "javascript:alert(1)",
	})
	if strings.Contains(e.Attribution, "evil.example") || e.SourceURL != "" {
		t.Fatalf("attribution/source not sanitized: %+v", e)
	}
	related, ok := sanitizeCachedRelated([]byte(`{"word":"cat","language":"en","related":["<script>x</script>kitten","https://evil.example"]}`))
	if !ok || strings.Contains(string(related), "<script>") {
		t.Fatalf("related cache not sanitized: %s", related)
	}
	search, ok := sanitizeCachedSearch([]byte(`{"query":"ca","limit":5,"skip":0,"words":["<b>cat</b>"]}`))
	if !ok || strings.Contains(string(search), "<b>") {
		t.Fatalf("search cache not sanitized: %s", search)
	}
}

func TestWave2NegativeCacheAndDegraded(t *testing.T) {
	fake := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{}}
	svc := &Service{
		store: newTestDictStore(t), cache: testDictCache(t), providers: []provider{fake},
		languages: map[string]string{"en": "English"},
	}
	body := []byte(`{"word":"missingword","language":"en"}`)
	for i := 0; i < 3; i++ {
		if _, err := svc.lookup(context.Background(), body); err == nil || !strings.Contains(err.Error(), core.ErrNotFound.Error()) {
			t.Fatalf("lookup miss err = %v", err)
		}
	}
	if fake.calls != 1 {
		t.Fatalf("provider called %d times for missing word, want 1 (negative cache)", fake.calls)
	}
	degraded := New(Config{DictionaryConfig: platformconfig.DictionaryConfig{}})
	for _, ep := range degraded.Endpoints() {
		if ep.Name == "languages" {
			continue
		}
		if _, err := ep.Handler(context.Background(), []byte(`{}`)); err == nil {
			t.Fatalf("degraded endpoint %s must fail loudly", ep.Name)
		}
	}
}
