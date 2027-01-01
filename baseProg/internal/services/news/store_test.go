package news

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// testMongoOnce shares one connection (to this repo's docker-compose Mongo
// — see docker-compose.yml, port 27018 by default) across the whole test
// binary run. Override with MONGO_TEST_URL if that port isn't what your
// environment uses.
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

func newTestStore(t *testing.T) *Store {
	t.Helper()
	client := testMongoClient(t)
	ctx := context.Background()
	// A fresh, unique collection per test so tests don't see each other's data.
	coll := client.Database("baseprog_test").Collection(t.Name())
	t.Cleanup(func() { coll.Drop(context.Background()) })
	store, err := NewStore(ctx, coll)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func TestUpsertAll(t *testing.T) {
	ctx := context.Background()

	t.Run("new article appears in changed", func(t *testing.T) {
		s := newTestStore(t)
		changed, err := s.UpsertAll(ctx, map[string]Article{
			"1": {ID: "1", Title: "First", URL: "https://example.com/1", Source: "hackernews", PublishedAt: "2026-08-05 12:00:00"},
		})
		if err != nil {
			t.Fatalf("UpsertAll: %v", err)
		}
		if len(changed) != 1 {
			t.Fatalf("expected 1 changed article, got %d", len(changed))
		}
	})

	t.Run("unchanged article is not reported as changed", func(t *testing.T) {
		s := newTestStore(t)
		a := Article{ID: "1", Title: "First", URL: "https://example.com/1", Source: "hackernews", PublishedAt: "2026-08-05 12:00:00"}
		if _, err := s.UpsertAll(ctx, map[string]Article{"1": a}); err != nil {
			t.Fatalf("first UpsertAll: %v", err)
		}
		changed, err := s.UpsertAll(ctx, map[string]Article{"1": a})
		if err != nil {
			t.Fatalf("second UpsertAll: %v", err)
		}
		if len(changed) != 0 {
			t.Fatalf("expected 0 changed articles for an identical upsert, got %d: %v", len(changed), changed)
		}
	})

	t.Run("changed article is reported", func(t *testing.T) {
		s := newTestStore(t)
		if _, err := s.UpsertAll(ctx, map[string]Article{
			"1": {ID: "1", Title: "First", URL: "https://example.com/1", Source: "hackernews", PublishedAt: "2026-08-05 12:00:00"},
		}); err != nil {
			t.Fatalf("first UpsertAll: %v", err)
		}
		changed, err := s.UpsertAll(ctx, map[string]Article{
			"1": {ID: "1", Title: "First (updated title)", URL: "https://example.com/1", Source: "hackernews", PublishedAt: "2026-08-05 12:00:00"},
		})
		if err != nil {
			t.Fatalf("second UpsertAll: %v", err)
		}
		if len(changed) != 1 {
			t.Fatalf("expected 1 changed article, got %d", len(changed))
		}
		if got := changed["1"].Title; got != "First (updated title)" {
			t.Fatalf("expected updated title in changed map, got %q", got)
		}
	})
}

func TestGetAndAll(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, err := s.UpsertAll(ctx, map[string]Article{
		"1": {ID: "1", Title: "A", PublishedAt: "2026-08-05 10:00:00"},
		"2": {ID: "2", Title: "B", PublishedAt: "2026-08-05 12:00:00"},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	a, ok, err := s.Get(ctx, "1")
	if err != nil || !ok || a.Title != "A" {
		t.Fatalf("Get(1) = %+v, %v, %v", a, ok, err)
	}

	_, ok, err = s.Get(ctx, "nope")
	if err != nil || ok {
		t.Fatalf("Get(nope) should be not-found, got ok=%v err=%v", ok, err)
	}

	all, err := s.All(ctx, 0)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 articles, got %d", len(all))
	}
	// Newest first.
	if all[0].ID != "2" {
		t.Fatalf("expected newest article (id 2) first, got %+v", all[0])
	}
}

func TestSearchFiltersAndReturnsSummaries(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, err := s.UpsertAll(ctx, map[string]Article{
		// Full text is stored/served only under an explicit grant
		// (NEWS-22); without it enforceLicense strips the body and
		// has_content correctly excludes the article.
		"1": {ID: "1", Title: "Global economy report", Publisher: "Example", Language: "en", Country: "US", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true, ContentText: "full body", ExtractionStatus: ExtractionExtracted, PublishedAt: "2026-08-05 10:00:00"},
		"2": {ID: "2", Title: "گزارش فناوری", Publisher: "نمونه", Language: "fa", Country: "IR", ExtractionStatus: ExtractionMetadataOnly, PublishedAt: "2026-08-05 11:00:00"},
	})
	if err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	hasContent := true
	got, err := s.Search(ctx, SearchFilter{Language: "en", Country: "US", HasContent: &hasContent, Limit: 10})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("unexpected search result: %+v", got)
	}
}
