package fortune

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Inspector probe (checkpoint 84): 3 ghazals at order 1,2,3; ghazal 2 is
// removed upstream and ghazal 3 shifts to order 2. The old sync hit
// DuplicateKey on order_1 forever because the deleted record kept its
// old order while the shifted record was upserted onto it.
func TestRound2DeleteAndShiftDoesNotLock(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	items := map[string]Fortune{}
	for i := 1; i <= 3; i++ {
		f := fixtureFortune(i, fmt.Sprint(i), []string{fmt.Sprintf("verse %d", i)})
		items[f.ID] = f
	}
	if _, _, err := store.UpsertAll(ctx, items); err != nil {
		t.Fatal(err)
	}
	// Delete ghazal 2, shift ghazal 3 up to order 2.
	shifted := items["ganjoor-3"]
	shifted.Order = 2
	next := map[string]Fortune{"ganjoor-1": items["ganjoor-1"], "ganjoor-3": shifted}
	changed, deleted, err := store.UpsertAll(ctx, next)
	if err != nil {
		t.Fatalf("delete+shift locked sync: %v", err)
	}
	if len(deleted) != 1 || deleted[0] != "ganjoor-2" {
		t.Fatalf("deleted=%v want [ganjoor-2]", deleted)
	}
	if _, ok := changed["ganjoor-3"]; !ok {
		t.Fatalf("order shift not reported changed: %v", changed)
	}
	if _, ok := changed["ganjoor-2"]; ok {
		t.Fatal("deleted ghazal in changed map would resurrect it for consumers")
	}
	all, err := store.All(ctx)
	if err != nil || len(all) != 2 || all[0].ID != "ganjoor-1" || all[1].ID != "ganjoor-3" || all[1].Order != 2 {
		t.Fatalf("corpus after delete+shift: %v %v", all, err)
	}
	// Repeating the same cycle is a no-op, not a lock.
	changed, deleted, err = store.UpsertAll(ctx, next)
	if err != nil || len(changed) != 0 || len(deleted) != 0 {
		t.Fatalf("repeat cycle: changed=%v deleted=%v err=%v", changed, deleted, err)
	}
}

// Realistic Ganjoor removal: deleting 1 ghazal shifts every later ghazal
// up by one; the whole shift must land in one cycle, twice in a row.
func TestRound2DeleteOneShiftsAllLater(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	const n = 20
	items := map[string]Fortune{}
	for i := 1; i <= n; i++ {
		f := fixtureFortune(i, fmt.Sprint(i), []string{fmt.Sprintf("verse %d", i)})
		items[f.ID] = f
	}
	if _, _, err := store.UpsertAll(ctx, items); err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 2; cycle++ {
		next := map[string]Fortune{}
		for i := 1; i <= n; i++ {
			if i == 5 {
				continue // deleted upstream
			}
			f := items[fmt.Sprintf("ganjoor-%d", i)]
			if i > 5 {
				f.Order = i - 1
			}
			next[f.ID] = f
		}
		changed, deleted, err := store.UpsertAll(ctx, next)
		if err != nil {
			t.Fatalf("cycle %d delete+shift all: %v", cycle, err)
		}
		if cycle == 0 {
			if len(deleted) != 1 || deleted[0] != "ganjoor-5" || len(changed) != n-5 {
				t.Fatalf("cycle 0 changed=%d deleted=%v", len(changed), deleted)
			}
		} else if len(changed) != 0 || len(deleted) != 0 {
			t.Fatalf("cycle 1 repeat not no-op: changed=%v deleted=%v", changed, deleted)
		}
		all, err := store.All(ctx)
		if err != nil || len(all) != n-1 {
			t.Fatalf("cycle %d corpus len=%d err=%v", cycle, len(all), err)
		}
		for i, f := range all {
			if f.Order != i+1 {
				t.Fatalf("cycle %d position %d order=%d id=%s", cycle, i, f.Order, f.ID)
			}
			if f.ID == "ganjoor-5" {
				t.Fatalf("cycle %d deleted ghazal still stored", cycle)
			}
		}
	}
}

// Inspector probe (checkpoint 84): deleting the last ghazal with no
// other change reported changed=0 and left both caches serving the
// deleted ghazal until TTL. Deletion-only must invalidate corpus and
// item caches, bump the corpus version, and publish.
func TestRound2DeletionOnlyInvalidatesCachesAndPublishes(t *testing.T) {
	store := newTestStore(t)
	cache := newTestCache(t)
	ctx := context.Background()
	keep := fixtureFortune(1, "1", []string{"keep"})
	gone := fixtureFortune(2, "2", []string{"gone"})
	fetcher := &fakeFetcher{items: map[string]Fortune{keep.ID: keep, gone.ID: gone}}
	var published [][]byte
	agent := &syncAgent{client: fetcher, store: store, cache: cache, timeout: time.Second,
		publish: func(subject string, data []byte) error { published = append(published, data); return nil }}
	if err := agent.Run(ctx); err != nil {
		t.Fatal(err)
	}
	// Prime both caches as a reader would.
	if err := cache.Set(ctx, corpusCacheKey, []byte(`[{"id":"ganjoor-2"}]`), corpusCacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set(ctx, "fortune:item:"+gone.ID, []byte(`{"id":"ganjoor-2"}`), itemCacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	versionBefore, _ := cache.Get(ctx, corpusVersionKey).Result()
	published = nil
	// Deletion-only sync: same keep, gone removed, nothing else changes.
	fetcher.items = map[string]Fortune{keep.ID: keep}
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("deletion-only sync: %v", err)
	}
	if _, err := cache.Get(ctx, corpusCacheKey).Result(); err != redis.Nil {
		t.Fatalf("corpus cache survived deletion-only sync: %v", err)
	}
	if _, err := cache.Get(ctx, "fortune:item:"+gone.ID).Result(); err != redis.Nil {
		t.Fatalf("item cache of deleted ghazal survived: %v", err)
	}
	versionAfter, _ := cache.Get(ctx, corpusVersionKey).Result()
	if versionAfter == versionBefore {
		t.Fatalf("corpus version not bumped on deletion-only sync: %q", versionAfter)
	}
	if len(published) != 1 {
		t.Fatalf("deletion-only sync published %d events, want 1", len(published))
	}
	var payload map[string]Fortune
	if err := json.Unmarshal(published[0], &payload); err != nil || len(payload) != 0 {
		t.Fatalf("deletion-only payload=%s err=%v, want empty map", published[0], err)
	}
	// The deleted ghazal is not served after the sync.
	svc := &Service{store: store, cache: cache, loc: loadTehranLocation("Asia/Tehran"), now: time.Now}
	if _, err := svc.item(ctx, []byte(`{"id":"ganjoor-2"}`)); err == nil {
		t.Fatal("deleted ghazal still served by item")
	}
	out, err := svc.hafez(ctx, nil)
	if err != nil || strings.Contains(string(out), "ganjoor-2") {
		t.Fatalf("hafez after deletion: %s %v", out, err)
	}
}

// Partial constraint (checkpoint 84): a stored foreign source_url must
// be re-validated on every read — daily, hafez, item, corpus cache,
// item cache and daily snapshot — not only on write.
func TestRound2ForeignSourceURLRevalidatedOnEveryRead(t *testing.T) {
	store := newTestStore(t)
	cache := newTestCache(t)
	ctx := context.Background()
	f := fixtureFortune(1, "1", []string{"verse"})
	f.SourceURL = "https://evil.example/x"
	if _, _, err := store.UpsertAll(ctx, map[string]Fortune{f.ID: f}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	svc := &Service{store: store, cache: cache, loc: loadTehranLocation("Asia/Tehran"), now: func() time.Time { return now }}
	assertClean := func(name string, out []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(string(out), "evil.example") {
			t.Fatalf("%s served foreign source_url: %s", name, out)
		}
	}
	out, err := svc.item(ctx, []byte(`{"id":"ganjoor-1"}`))
	assertClean("item from store", out, err)
	out, err = svc.hafez(ctx, nil)
	assertClean("hafez from store", out, err)
	out, err = svc.daily(ctx, []byte(`{"seed":"x"}`))
	assertClean("daily from store", out, err)

	// Poison every cache layer directly and read again.
	poison, _ := json.Marshal([]Fortune{f})
	if err := cache.Set(ctx, corpusCacheKey, poison, corpusCacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	date := tehranDate(now, svc.loc)
	if err := cache.Set(ctx, "fortune:daily-snapshot:"+date, poison, time.Hour).Err(); err != nil {
		t.Fatal(err)
	}
	poisonItem, _ := json.Marshal(f)
	if err := cache.Set(ctx, "fortune:item:"+f.ID, poisonItem, itemCacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	out, err = svc.hafez(ctx, nil)
	assertClean("hafez from corpus cache", out, err)
	out, err = svc.daily(ctx, []byte(`{"seed":"x"}`))
	assertClean("daily from snapshot cache", out, err)
	out, err = svc.item(ctx, []byte(`{"id":"ganjoor-1"}`))
	assertClean("item from item cache", out, err)

	// In-process daily snapshot (no Redis) is re-validated too.
	svc2 := &Service{store: store, loc: svc.loc, now: svc.now, dailySnap: map[string][]Fortune{date: {f}}}
	out, err = svc2.daily(ctx, []byte(`{"seed":"x"}`))
	assertClean("daily from in-process snapshot", out, err)
	// A valid ganjoor.net URL still passes through.
	good := fixtureFortune(1, "1", []string{"verse"})
	if got := sanitizeSourceURLs([]Fortune{good})[0].SourceURL; got != good.SourceURL {
		t.Fatalf("valid source_url stripped: %q", got)
	}
}

// Duplicate final orders are rejected before any write, leaving the
// stored corpus intact instead of half-shifted.
func TestRound2DuplicateOrderRejectedBeforeWrite(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	a := fixtureFortune(1, "1", []string{"a"})
	b := fixtureFortune(2, "2", []string{"b"})
	if _, _, err := store.UpsertAll(ctx, map[string]Fortune{a.ID: a, b.ID: b}); err != nil {
		t.Fatal(err)
	}
	b.Order = 1
	if _, _, err := store.UpsertAll(ctx, map[string]Fortune{a.ID: a, b.ID: b}); err == nil {
		t.Fatal("duplicate order accepted")
	}
	all, err := store.All(ctx)
	if err != nil || len(all) != 2 || all[0].Order != 1 || all[1].Order != 2 {
		t.Fatalf("stored corpus damaged by rejected sync: %v %v", all, err)
	}
}
