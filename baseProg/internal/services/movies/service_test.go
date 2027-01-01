package movies

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func testCache(t *testing.T) *redis.Client {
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

func TestListCacheKeyIncludesAllFilters(t *testing.T) {
	base := Filter{Query: "film", Language: "en", Region: "US", Genre: "Drama", Person: "Actor", Year: "2026", Limit: 10, Skip: 2}
	key := listCacheKey("search", base)
	variants := []Filter{{Query: "other", Language: "en", Region: "US", Genre: "Drama", Person: "Actor", Year: "2026", Limit: 10, Skip: 2}, {Query: "film", Language: "fa", Region: "US", Genre: "Drama", Person: "Actor", Year: "2026", Limit: 10, Skip: 2}, {Query: "film", Language: "en", Region: "IR", Genre: "Drama", Person: "Actor", Year: "2026", Limit: 10, Skip: 2}}
	for _, variant := range variants {
		if listCacheKey("search", variant) == key {
			t.Fatalf("cache collision for %+v", variant)
		}
	}
}

func TestSearchUsesOnlyLocalCache(t *testing.T) {
	ctx := context.Background()
	cache := testCache(t)
	svc := &Service{cache: cache}
	f := Filter{Query: "offline", Limit: 10}
	planted := []byte(`{"count":1,"movies":[{"id":1}]}`)
	if err := cache.Set(ctx, listCacheKey("search", f), planted, cacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	got, err := svc.search(ctx, []byte(`{"q":"offline","limit":"10"}`))
	if err != nil || string(got) != string(planted) {
		t.Fatalf("search=%s err=%v", got, err)
	}
}

func TestHandlersReturnSummariesAndFullItem(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	movie := Movie{ID: 5, Title: "Fixture Film", Overview: "full overview", CreditsJSON: `{"cast":[{"name":"Actor"}]}`, ReleaseDate: "2027-01-01", Region: "US", Language: "en-US", Trending: true, Upcoming: true, Source: "tmdb"}
	if _, _, err := store.UpsertAll(ctx, map[int64]Movie{5: movie}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	for name, call := range map[string]func(context.Context, []byte) ([]byte, error){"latest": svc.latest, "upcoming": svc.upcoming, "trending": svc.trending, "search": svc.search} {
		b, err := call(ctx, []byte(`{"region":"US","limit":"10"}`))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(b), "full overview") || strings.Contains(string(b), "credits_json") {
			t.Fatalf("%s leaked full fields: %s", name, b)
		}
	}
	full, err := svc.item(ctx, []byte(`{"id":"5"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(full), "full overview") || !strings.Contains(string(full), "credits_json") {
		t.Fatalf("item omitted full fields: %s", full)
	}
	var parsed Movie
	if err := json.Unmarshal(full, &parsed); err != nil || parsed.ID != 5 {
		t.Fatalf("item decode=%+v err=%v", parsed, err)
	}
}

func TestHandlersValidatePaginationYearAndID(t *testing.T) {
	svc := &Service{}
	for _, req := range []string{`{"limit":-1}`, `{"skip":"-1"}`, `{"year":"26"}`, `{"year":"abcd"}`} {
		if _, err := svc.search(context.Background(), []byte(req)); err == nil {
			t.Fatalf("accepted %s", req)
		}
	}
	if _, err := svc.item(context.Background(), []byte(`{"id":"bad"}`)); err == nil {
		t.Fatal("accepted invalid id")
	}
}

func TestItemNotFound(t *testing.T) {
	svc := &Service{store: newTestStore(t)}
	if _, err := svc.item(context.Background(), []byte(`{"id":999}`)); err == nil {
		t.Fatal("expected not found")
	}
}
