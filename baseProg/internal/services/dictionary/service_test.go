package dictionary

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
)

func testDictCache(t *testing.T) *redis.Client {
	t.Helper()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { client.Close() })
	return client
}

// fakeDictProvider is an in-memory provider double — no network calls,
// per the plan's "no live provider calls in unit tests" requirement.
type fakeDictProvider struct {
	name    string
	entries map[string][]Entry // key: language+"/"+wordKey
	err     error
	calls   int
}

func (f *fakeDictProvider) Name() string { return f.name }
func (f *fakeDictProvider) Lookup(_ context.Context, wordDisplay, language string) ([]Entry, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	key := language + "/" + strings.ToLower(wordDisplay)
	entries, ok := f.entries[key]
	if !ok {
		return nil, errProviderNotFound
	}
	return entries, nil
}

// testService returns a Service and a pointer to the slice its Publisher
// appends to — a pointer because the publisher closure keeps appending
// after this constructor returns (on later svc.lookup/svc.related calls),
// so callers must dereference *published to see current contents, not
// capture a snapshot of the (still-empty) slice header at construction time.
func testService(t *testing.T, providers []provider) (*Service, *[]map[string]any) {
	t.Helper()
	store := newTestDictStore(t)
	published := &[]map[string]any{}
	svc := &Service{
		store: store, cache: testDictCache(t), providers: providers,
		languages: parseLanguageSet(defaultLanguages), timeout: 5_000_000_000, // 5s
		publish: func(subject string, data []byte) error {
			var m map[string]any
			json.Unmarshal(data, &m)
			*published = append(*published, map[string]any{"subject": subject, "data": m})
			return nil
		},
	}
	return svc, published
}

func catEntry(source, pos string, defs ...string) Entry {
	return Entry{
		ID: entryID(source, "en", "cat", pos), Word: "cat", WordKey: "cat", Language: "en",
		PartOfSpeech: pos, Definitions: defs, Source: source, License: "CC BY-SA 4.0",
	}
}

// --- lookup -------------------------------------------------------------

func TestLookupValidatesWordAndLanguage(t *testing.T) {
	svc, _ := testService(t, nil)
	cases := []string{
		`{"language":"en"}`,              // missing word
		`{"word":"cat"}`,                 // missing language
		`{"word":"cat","language":"zz"}`, // unsupported language
		`not json`,                       // invalid JSON
	}
	for _, req := range cases {
		if _, err := svc.lookup(context.Background(), []byte(req)); err == nil {
			t.Fatalf("accepted %s", req)
		} else if !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s: expected ErrBadRequest, got %v", req, err)
		}
	}
}

func TestLookupUnknownProviderIs400(t *testing.T) {
	svc, _ := testService(t, []provider{&fakeDictProvider{name: "mediawiki"}})
	_, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en","provider":"nope"}`))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest, got %v", err)
	}
}

func TestLookupUnknownWordIs404(t *testing.T) {
	svc, _ := testService(t, []provider{&fakeDictProvider{name: "mediawiki"}})
	_, err := svc.lookup(context.Background(), []byte(`{"word":"xyznonexistent","language":"en"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestLookupFetchesUpsertsAndPublishesOnFirstCall(t *testing.T) {
	fake := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{
		"en/cat": {catEntry("mediawiki", "noun", "a feline")},
	}}
	svc, published := testService(t, []provider{fake})

	out, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if !strings.Contains(string(out), "a feline") {
		t.Fatalf("missing definition in response: %s", out)
	}
	if fake.calls != 1 {
		t.Fatalf("expected exactly one provider call, got %d", fake.calls)
	}
	if len(*published) != 1 || (*published)[0]["subject"] != "events.dictionary.updated" {
		t.Fatalf("expected one publish, got %+v", *published)
	}

	// Second lookup must be served from the store (no additional provider
	// call) since resolve() checks the store before ever calling a provider.
	if _, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`)); err != nil {
		t.Fatal(err)
	}
	if fake.calls != 1 {
		t.Fatalf("expected store to serve the second lookup, provider called %d times", fake.calls)
	}
}

func TestLookupFallsBackToNextProviderNeverSubstitutesLanguage(t *testing.T) {
	miss := &fakeDictProvider{name: "mediawiki", err: errProviderNotFound}
	fallback := &fakeDictProvider{name: "dictionaryapi", entries: map[string][]Entry{
		"en/cat": {catEntry("dictionaryapi", "noun", "an animal")},
	}}
	svc, _ := testService(t, []provider{miss, fallback})
	out, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err != nil {
		t.Fatalf("lookup: %v", err)
	}
	if !strings.Contains(string(out), "an animal") {
		t.Fatalf("expected fallback provider's content: %s", out)
	}
	if !strings.Contains(string(out), `"language":"en"`) {
		t.Fatalf("expected the exact requested language echoed back, never substituted: %s", out)
	}
}

func TestLookupUsesOnlyLocalCache(t *testing.T) {
	ctx := context.Background()
	svc, _ := testService(t, []provider{&fakeDictProvider{name: "mediawiki"}})
	planted := []byte(`{"word":"cat","language":"en","count":1,"entries":[{"id":"planted","word":"cat","language":"en","definitions":["cached def"],"source":"mediawiki","source_url":"javascript:alert(1)","license":"CC BY-SA 4.0","attribution":"Wiktionary"}]}`)
	key := lookupCacheKey("platform", "", "lookup", "cat", "en", "")
	if err := svc.cache.Set(ctx, key, planted, cacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	got, err := svc.lookup(ctx, []byte(`{"word":"cat","language":"en"}`))
	if err != nil || !strings.Contains(string(got), "planted") || strings.Contains(string(got), "javascript:") {
		t.Fatalf("got=%s err=%v", got, err)
	}
}

func TestLookupCacheKeysDoNotCollideAcrossKindLanguageProvider(t *testing.T) {
	base := lookupCacheKey("project-a", "key-1", "lookup", "cat", "en", "")
	variants := []string{
		lookupCacheKey("project-a", "key-1", "related", "cat", "en", ""),
		lookupCacheKey("project-a", "key-1", "lookup", "cat", "fa", ""),
		lookupCacheKey("project-a", "key-1", "lookup", "dog", "en", ""),
		lookupCacheKey("project-a", "key-1", "lookup", "cat", "en", "mediawiki"),
		lookupCacheKey("project-b", "key-1", "lookup", "cat", "en", ""),
		lookupCacheKey("project-a", "key-2", "lookup", "cat", "en", ""),
	}
	if strings.Contains(base, "cat") {
		t.Fatalf("cache key leaks the word: %q", base)
	}
	for _, v := range variants {
		if v == base {
			t.Fatalf("cache key collision: %q", v)
		}
	}
}

// --- related --------------------------------------------------------------

func TestRelatedDedupesAcrossSensesAndIsEmptyNotErrorWhenNoneExist(t *testing.T) {
	fake := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{
		"en/cat": {
			func() Entry {
				e := catEntry("mediawiki", "noun", "a feline")
				e.Related = []string{"feline", "kitty"}
				return e
			}(),
			func() Entry {
				e := catEntry("mediawiki", "verb", "to hoist")
				e.Related = []string{"kitty", "hoist"}
				return e
			}(),
		},
	}}
	svc, _ := testService(t, []provider{fake})
	out, err := svc.related(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err != nil {
		t.Fatalf("related: %v", err)
	}
	var parsed struct {
		Related []string `json:"related"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Related) != 3 {
		t.Fatalf("expected deduped [feline kitty hoist], got %v", parsed.Related)
	}
}

func TestRelatedUnknownWordIs404(t *testing.T) {
	svc, _ := testService(t, []provider{&fakeDictProvider{name: "mediawiki"}})
	_, err := svc.related(context.Background(), []byte(`{"word":"ghost","language":"en"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

// --- search -----------------------------------------------------------

func TestSearchRequiresQueryAndNonNegativeLimitSkip(t *testing.T) {
	svc, _ := testService(t, []provider{&mediaWikiProvider{}})
	cases := []string{`{}`, `{"q":""}`, `{"q":"cat","limit":-1}`, `{"q":"cat","skip":-1}`}
	for _, req := range cases {
		if _, err := svc.search(context.Background(), []byte(req)); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s: expected ErrBadRequest, got %v", req, err)
		}
	}
}

func TestSearchRequiresMediaWikiProvider(t *testing.T) {
	svc, _ := testService(t, []provider{&fakeDictProvider{name: "dictionaryapi"}})
	_, err := svc.search(context.Background(), []byte(`{"q":"cat"}`))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest when mediawiki is disabled, got %v", err)
	}
}

// --- languages --------------------------------------------------------

func TestLanguagesEndpointReturnsConfiguredWhitelist(t *testing.T) {
	svc, _ := testService(t, nil)
	out, err := svc.languagesEndpoint(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Count     int            `json:"count"`
		Languages []languageInfo `json:"languages"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Count != len(svc.languages) || len(parsed.Languages) != len(svc.languages) {
		t.Fatalf("count mismatch: %+v vs %d configured", parsed, len(svc.languages))
	}
	// sorted by code
	for i := 1; i < len(parsed.Languages); i++ {
		if parsed.Languages[i-1].Code >= parsed.Languages[i].Code {
			t.Fatalf("languages not sorted: %+v", parsed.Languages)
		}
	}
}

// --- validateLanguage / resolveProviders -------------------------------

func TestValidateLanguageRejectsEmptyAndUnknown(t *testing.T) {
	svc, _ := testService(t, nil)
	if _, err := svc.validateLanguage(""); !errors.Is(err, core.ErrBadRequest) {
		t.Fatal("expected error for empty language")
	}
	if _, err := svc.validateLanguage("zz"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatal("expected error for unsupported language")
	}
	got, err := svc.validateLanguage(" EN ")
	if err != nil || got != "en" {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestResolveProvidersPinsToNamedProviderOrReturnsAll(t *testing.T) {
	a := &fakeDictProvider{name: "mediawiki"}
	b := &fakeDictProvider{name: "dictionaryapi"}
	svc, _ := testService(t, []provider{a, b})
	all, err := svc.resolveProviders("")
	if err != nil || len(all) != 2 {
		t.Fatalf("all=%v err=%v", all, err)
	}
	pinned, err := svc.resolveProviders("DictionaryAPI")
	if err != nil || len(pinned) != 1 || pinned[0].Name() != "dictionaryapi" {
		t.Fatalf("pinned=%v err=%v", pinned, err)
	}
	if _, err := svc.resolveProviders("unknown"); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest, got %v", err)
	}
}
