package jokes

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/elastic/go-elasticsearch/v8"
)

// testMongoOnce shares one connection (to this repo's docker-compose Mongo
// — see docker-compose.yml, port 27018 by default) across the whole test
// binary run. Override with MONGO_TEST_URL if that port isn't what your
// environment uses. Same pattern as news/movies store_test.go.
var (
	testMongoOnce sync.Once
	testMongoErr  error
	testClient    *mongo.Client
)

func testMongoClient(t *testing.T) *mongo.Client {
	t.Helper()
	testMongoOnce.Do(func() {
		url := os.Getenv("MONGO_TEST_URL")
		if url == "" {
			url = "mongodb://127.0.0.1:27018"
		}
		client, err := mongo.Connect(options.Client().ApplyURI(url))
		if err != nil {
			testMongoErr = err
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx, nil); err != nil {
			testMongoErr = err
			return
		}
		testClient = client
	})
	if testMongoErr != nil {
		t.Skipf("mongo not reachable (start this repo's docker-compose, or set MONGO_TEST_URL): %v", testMongoErr)
	}
	return testClient
}

// newTestStore builds a Store against the real test Mongo with no
// Elasticsearch client (es == nil) — fine for every test that doesn't
// call Search. Search-exercising tests use newTestStoreWithES instead
// (see elastic_test.go).
func newTestStore(t *testing.T) *Store {
	t.Helper()
	return newTestStoreWithES(t, nil)
}

func newTestStoreWithES(t *testing.T, es *elasticsearch.Client) *Store {
	t.Helper()
	client := testMongoClient(t)
	ctx := context.Background()
	coll := client.Database("baseprog_test").Collection(t.Name())
	t.Cleanup(func() { coll.Drop(context.Background()) })
	store, err := NewStore(ctx, coll, es)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func TestUpsertAllDedupesAndDetectsChanges(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	id := contentID("en", "Why did the chicken cross the road?", "To get to the other side.")
	j := Joke{ID: id, Setup: "Why did the chicken cross the road?", Delivery: "To get to the other side.", Language: "en", Category: "general", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()}

	changed, err := s.UpsertAll(ctx, map[string]Joke{id: j})
	if err != nil || len(changed) != 1 {
		t.Fatalf("first upsert changed=%v err=%v", changed, err)
	}

	// Re-fetching identical content (new UpdatedAt only) must not report a change.
	same := j
	same.UpdatedAt = same.UpdatedAt.Add(time.Hour)
	changed, err = s.UpsertAll(ctx, map[string]Joke{id: same})
	if err != nil || len(changed) != 0 {
		t.Fatalf("timestamp-only upsert changed=%v err=%v", changed, err)
	}

	// A second provider producing byte-identical content collapses onto
	// the same ID — this is the "SHA-256 content-ID dedup" plan 009 asks for.
	fromOtherProvider := j
	fromOtherProvider.Source = "another-provider"
	fromOtherProviderID := contentID("en", "Why did the chicken cross the road?", "To get to the other side.")
	if fromOtherProviderID != id {
		t.Fatalf("expected same content ID across providers, got %q vs %q", fromOtherProviderID, id)
	}

	// Actual content change is reported.
	changedJoke := j
	changedJoke.Delivery = "Because it wanted chicken nuggets."
	newID := contentID("en", changedJoke.Setup, changedJoke.Delivery)
	changedJoke.ID = newID
	changed, err = s.UpsertAll(ctx, map[string]Joke{newID: changedJoke})
	if err != nil || len(changed) != 1 {
		t.Fatalf("content-change upsert changed=%v err=%v", changed, err)
	}
}

func TestGetHidesNothingAtStoreLayer(t *testing.T) {
	// The store itself has no safety opinion — that's service.go's job
	// (resolveSafe). Store.Get returns whatever is stored, safe or not.
	ctx := context.Background()
	s := newTestStore(t)
	unsafe := Joke{ID: "unsafe-1", Text: "placeholder unsafe fixture", Language: "en", Category: "dark", Safe: false, Source: "fixture", License: "fixture", UpdatedAt: time.Now()}
	if _, err := s.UpsertAll(ctx, map[string]Joke{"unsafe-1": unsafe}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Get(ctx, "unsafe-1")
	if err != nil || !ok || got.Safe {
		t.Fatalf("Get(unsafe-1) = %+v, ok=%v, err=%v", got, ok, err)
	}
	_, ok, err = s.Get(ctx, "nope")
	if err != nil || ok {
		t.Fatalf("Get(nope) should be not-found, got ok=%v err=%v", ok, err)
	}
}

func seedJokes(t *testing.T, s *Store) {
	t.Helper()
	ctx := context.Background()
	jokes := map[string]Joke{
		"en-safe-pun":     {ID: "en-safe-pun", Text: "A safe English pun fixture.", Language: "en", Category: "pun", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
		"en-safe-tech":    {ID: "en-safe-tech", Text: "A safe English tech joke fixture.", Language: "en", Category: "tech", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
		"en-unsafe-dark":  {ID: "en-unsafe-dark", Text: "An unsafe placeholder fixture, not real offensive content.", Language: "en", Category: "dark", Safe: false, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
		"fa-safe-general": {ID: "fa-safe-general", Text: "این یک جوک نمونه‌ی فارسی و امن است.", Language: "fa", Category: "general", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
	}
	if _, err := s.UpsertAll(ctx, jokes); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

// Store.Search's own tests (against a fake Elasticsearch server, plus a
// real-Elasticsearch integration test) live in elastic_test.go — Search no
// longer touches Mongo's query layer directly (see store.go), only
// hydrate() does, once Elasticsearch has already picked the IDs.

func TestRandomRespectsFilterAndCap(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedJokes(t, s)

	trueVal := true
	got, err := s.Random(ctx, Filter{Language: "en", Safe: &trueVal}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 safe English jokes even with n=100, got %d", len(got))
	}
	for _, j := range got {
		if !j.Safe {
			t.Fatalf("Random leaked unsafe joke: %+v", j)
		}
	}
}

func TestCategoriesSafeOnlyExcludesUnsafeOnlyCategories(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	seedJokes(t, s)

	safeCats, err := s.Categories(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range safeCats {
		if c == "dark" {
			t.Fatalf("safe-only categories leaked unsafe-only category: %v", safeCats)
		}
	}

	allCats, err := s.Categories(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range allCats {
		if c == "dark" {
			found = true
		}
	}
	if !found {
		t.Fatalf("unrestricted categories missing 'dark': %v", allCats)
	}
}
