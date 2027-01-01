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
	related, ok := sanitizeCachedRelated([]byte(`{"word":"cat","language":"en","related":["<script>x</script>kitten","https://evil.example"]}`), "en")
	if !ok || strings.Contains(string(related), "<script>") {
		t.Fatalf("related cache not sanitized: %s", related)
	}
	search, ok := sanitizeCachedSearch([]byte(`{"query":"ca","limit":5,"skip":0,"words":["<b>cat</b>"]}`), 5, 0)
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

// Checkpoint 96 probes: attribution without ://, poisoned cache
// language/limit/skip, degraded behaviour.
func TestRound2AttributionAndCachePoison(t *testing.T) {
	for _, raw := range []string{
		"Wiktionary //evil.example/x (CC BY-SA)",
		"Wiktionary javascript:alert(1) (CC BY-SA)",
		"Wiktionary data:text/html;base64,AAAA (CC BY-SA)",
	} {
		got := sanitizeAttribution(raw)
		if strings.Contains(got, "evil.example") || strings.Contains(got, "javascript:") ||
			strings.Contains(got, "data:") {
			t.Fatalf("attribution %q not sanitized: %q", raw, got)
		}
	}
	if _, ok := sanitizeCachedRelated(
		[]byte(`{"word":"cat","language":"fa","related":["kitten"]}`), "en"); ok {
		t.Fatal("related cache with wrong language accepted")
	}
	if _, ok := sanitizeCachedSearch(
		[]byte(`{"query":"ca","limit":-5,"skip":999999,"words":["cat"]}`), 5, 0); ok {
		t.Fatal("search cache with negative limit / huge skip accepted")
	}
	degraded := &Service{degraded: true, languages: map[string]string{}}
	if degraded.Agents() != nil {
		t.Fatal("degraded dictionary must have no agent")
	}
	for _, ep := range degraded.Endpoints() {
		if ep.Name == "languages" {
			continue
		}
		if _, err := ep.Handler(context.Background(), []byte(`{}`)); err == nil ||
			!strings.Contains(err.Error(), "unavailable") {
			t.Fatalf("endpoint %s degraded error = %v", ep.Name, err)
		}
	}
}
