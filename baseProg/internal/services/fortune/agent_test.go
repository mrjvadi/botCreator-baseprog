package fortune

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type fakeFetcher struct {
	items map[string]Fortune
	err   error
	calls int
}

func (f *fakeFetcher) FetchAll(context.Context) (map[string]Fortune, error) {
	f.calls++
	return f.items, f.err
}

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

func TestAgentPublishesOnlyOnChangeAndInvalidatesCache(t *testing.T) {
	store := newTestStore(t)
	cache := newTestCache(t)
	ctx := context.Background()

	// Prime the corpus cache so we can prove it gets invalidated.
	if err := cache.Set(ctx, corpusCacheKey, []byte(`[{"id":"stale"}]`), corpusCacheTTL).Err(); err != nil {
		t.Fatalf("prime cache: %v", err)
	}

	f := fixtureFortune(1, "1", []string{"بیت اول"})
	fetcher := &fakeFetcher{items: map[string]Fortune{f.ID: f}}
	var published []byte
	agent := &syncAgent{client: fetcher, store: store, cache: cache, timeout: time.Second, publish: func(subject string, data []byte) error {
		if subject != "events.fortune.updated" {
			t.Fatalf("unexpected publish subject %q", subject)
		}
		published = data
		return nil
	}}

	if err := agent.Run(ctx); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if fetcher.calls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", fetcher.calls)
	}
	if len(published) == 0 {
		t.Fatalf("expected a publish on the first (new) sync")
	}
	if _, err := cache.Get(ctx, corpusCacheKey).Result(); err != redis.Nil {
		t.Fatalf("expected the corpus cache to be invalidated after a change, err=%v", err)
	}

	// Re-priming and re-running with identical content must not publish
	// again or invalidate the cache — plans/010 step 4: only publish on
	// actual corpus changes, never a no-op sync.
	if err := cache.Set(ctx, corpusCacheKey, []byte(`[{"id":"warm"}]`), corpusCacheTTL).Err(); err != nil {
		t.Fatalf("re-prime cache: %v", err)
	}
	published = nil
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if len(published) != 0 {
		t.Fatalf("expected no publish for an unchanged sync, got %s", published)
	}
	val, err := cache.Get(ctx, corpusCacheKey).Result()
	if err != nil || val != `[{"id":"warm"}]` {
		t.Fatalf("expected the corpus cache to survive an unchanged sync, got %q, %v", val, err)
	}
}

func TestAgentPropagatesFetchError(t *testing.T) {
	store := newTestStore(t)
	fetcher := &fakeFetcher{err: context.DeadlineExceeded}
	agent := &syncAgent{client: fetcher, store: store, timeout: time.Second}
	if err := agent.Run(context.Background()); err == nil {
		t.Fatalf("expected the fetch error to propagate")
	}
}
