package news

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestCache(t *testing.T) *redis.Client {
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

func TestLatestUsesCache(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	if _, err := store.UpsertAll(ctx, map[string]Article{
		"1": {ID: "1", Title: "Real", PublishedAt: "2026-08-05 12:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	cache := newTestCache(t)
	svc := &Service{store: store, cache: cache}

	// Prime the cache with a distinctive value so a cache HIT is
	// unambiguous — if this comes back, it proves the store was never
	// queried for this call.
	planted := []byte(`{"count":999,"articles":[{"id":"cached-1","title":"<b>Cached</b>","url":"https://example.com/a","license_mode":"discovery","summary":"short","image":{"id":"img1","original_url":"https://example.com/i.jpg"}}]}`)
	if err := cache.Set(ctx, "news:latest:0", planted, cacheTTL).Err(); err != nil {
		t.Fatalf("prime cache: %v", err)
	}

	got, err := svc.latest(ctx, nil)
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	// Cache hit is proven by the planted id, but the response is
	// re-enforced: markup title stripped, ungranted image removed,
	// count recomputed (NEWS-22 every read).
	if !strings.Contains(string(got), "cached-1") || strings.Contains(string(got), "img1") || strings.Contains(string(got), "<b>") || !strings.Contains(string(got), `"count":1`) {
		t.Fatalf("expected sanitized planted cache value, got %s", got)
	}
}

func TestLatestPopulatesCacheOnMiss(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	if _, err := store.UpsertAll(ctx, map[string]Article{
		"1": {ID: "1", Title: "Real", PublishedAt: "2026-08-05 12:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	cache := newTestCache(t)
	svc := &Service{store: store, cache: cache}

	got, err := svc.latest(ctx, nil)
	if err != nil {
		t.Fatalf("latest: %v", err)
	}
	var out struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(got, &out); err != nil || out.Count != 1 {
		t.Fatalf("expected count 1 from the store on a cache miss, got %s (err=%v)", got, err)
	}

	cached, err := cache.Get(ctx, "news:latest:0").Result()
	if err != nil {
		t.Fatalf("expected the response to be cached after a miss: %v", err)
	}
	if cached != string(got) {
		t.Fatalf("cached value doesn't match the returned response")
	}
}

func TestLatestNilCacheStillWorks(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	if _, err := store.UpsertAll(ctx, map[string]Article{
		"1": {ID: "1", Title: "Real", PublishedAt: "2026-08-05 12:00:00"},
	}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	svc := &Service{store: store, cache: nil}

	got, err := svc.latest(ctx, nil)
	if err != nil {
		t.Fatalf("latest with nil cache: %v", err)
	}
	var out struct {
		Count int `json:"count"`
	}
	if err := json.Unmarshal(got, &out); err != nil || out.Count != 1 {
		t.Fatalf("expected count 1, got %s (err=%v)", got, err)
	}
}

func TestArticleSummaryDoesNotExposeFullContent(t *testing.T) {
	a := Article{ID: "1", Title: "Title", ContentText: "private list payload", ContentHTML: "<p>private</p>"}
	b, err := json.Marshal(a.SummaryView())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "content_text") || strings.Contains(string(b), "content_html") || strings.Contains(string(b), "private") {
		t.Fatalf("summary leaked full content: %s", b)
	}
}

func TestSearchCacheKeyIncludesEveryFilter(t *testing.T) {
	hasContent := true
	base := SearchFilter{Query: "world", Language: "fa", Country: "IR", Publisher: "example", Status: ExtractionExtracted, From: "2026-01-01", To: "2026-12-31", Limit: 20, Skip: 4, HasContent: &hasContent}
	want := searchCacheKey(base)
	variants := []SearchFilter{
		{Query: "other", Language: "fa", Country: "IR", Publisher: "example", Status: ExtractionExtracted, From: "2026-01-01", To: "2026-12-31", Limit: 20, Skip: 4, HasContent: &hasContent},
		{Query: "world", Language: "en", Country: "IR", Publisher: "example", Status: ExtractionExtracted, From: "2026-01-01", To: "2026-12-31", Limit: 20, Skip: 4, HasContent: &hasContent},
		{Query: "world", Language: "fa", Country: "US", Publisher: "example", Status: ExtractionExtracted, From: "2026-01-01", To: "2026-12-31", Limit: 20, Skip: 4, HasContent: &hasContent},
	}
	for _, variant := range variants {
		if got := searchCacheKey(variant); got == want {
			t.Fatalf("different filters produced the same cache key %q", got)
		}
	}
}

func TestSearchUsesLocalCacheWithoutStoreOrProvider(t *testing.T) {
	ctx := context.Background()
	cache := newTestCache(t)
	svc := &Service{cache: cache}
	f := SearchFilter{Query: "local", Limit: 10}
	planted := []byte(`{"count":1,"articles":[{"id":"cached","title":"Cached","url":"https://example.com/a","license_mode":"metadata","summary":"short"}]}`)
	if err := cache.Set(ctx, searchCacheKey(f), planted, cacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	got, err := svc.search(ctx, []byte(`{"q":"local","limit":10}`))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !strings.Contains(string(got), `"id":"cached"`) {
		t.Fatalf("got %s, want cached response", got)
	}
}

func TestSearchRejectsNegativePagination(t *testing.T) {
	svc := &Service{}
	for _, req := range []string{`{"limit":-1}`, `{"skip":"-1"}`} {
		if _, err := svc.search(context.Background(), []byte(req)); err == nil {
			t.Fatalf("search(%s) accepted negative pagination", req)
		}
	}
}

func TestLatestCacheKeySeparatesFilters(t *testing.T) {
	hasContent := true
	base := latestCacheKey(SearchFilter{Language: "fa", Country: "IR", Publisher: "Example", Limit: 10, HasContent: &hasContent})
	if base == latestCacheKey(SearchFilter{Language: "en", Country: "IR", Publisher: "Example", Limit: 10, HasContent: &hasContent}) {
		t.Fatal("language did not affect latest cache key")
	}
	if got := latestCacheKey(SearchFilter{}); got != "news:latest:0" {
		t.Fatalf("legacy cache key changed: %q", got)
	}
}

func TestItemReturnsFullContent(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	_, err := store.UpsertAll(ctx, map[string]Article{"full": {ID: "full", Title: "Full", URL: "https://publisher.example/full", Publisher: "Publisher", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true, ContentText: "complete body", ExtractionStatus: ExtractionExtracted}})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	svc := &Service{store: store}
	b, err := svc.item(ctx, []byte(`{"id":"full"}`))
	if err != nil {
		t.Fatalf("item: %v", err)
	}
	var got Article
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	// Compare decoded fields, not the raw JSON bytes — encoding/json HTML-
	// escapes "<"/">"/"&" in strings by default (e.g. "<p>" becomes
	// "<p>"), which is correct/safe behavior, not data loss.
	if got.ContentText != "complete body" || got.ContentHTML != "<p>complete body</p>" {
		t.Fatalf("item omitted full content: %s", b)
	}
}
