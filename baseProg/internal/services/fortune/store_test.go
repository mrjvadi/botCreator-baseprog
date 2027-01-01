package fortune

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// testMongoOnce shares one connection (to this repo's docker-compose
// Mongo, port 27018 by default) across the whole test binary run —
// mirrors news/store_test.go and movies/store_test.go exactly.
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
	coll := client.Database("baseprog_test").Collection(t.Name())
	t.Cleanup(func() { coll.Drop(context.Background()) })
	store, err := NewStore(ctx, coll)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func fixtureFortune(order int, title string, verses []string) Fortune {
	return Fortune{
		ID:          "ganjoor-" + title,
		PoemID:      order,
		Order:       order,
		Title:       title,
		Verses:      verses,
		Source:      "ganjoor",
		SourceURL:   "https://ganjoor.net/hafez/ghazal/sh" + title,
		License:     "public domain",
		ContentHash: canonicalHash(title, verses),
	}
}

func TestUpsertAllReportsNewAndUnchangedByContentHash(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	f := fixtureFortune(1, "1", []string{"بیت اول", "بیت دوم"})
	changed, _, err := s.UpsertAll(ctx, map[string]Fortune{f.ID: f})
	if err != nil {
		t.Fatalf("UpsertAll (new): %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 new record reported changed, got %d", len(changed))
	}

	// Re-upserting the exact same content must not be reported as changed
	// — this is the ContentHash comparison plans/010 step 1 calls for,
	// since Verses is a slice and can't be compared with Go's `!=`.
	changed, _, err = s.UpsertAll(ctx, map[string]Fortune{f.ID: f})
	if err != nil {
		t.Fatalf("UpsertAll (unchanged): %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected 0 changed for identical content, got %d: %v", len(changed), changed)
	}

	// Changing a verse changes the hash, so it must be reported.
	f2 := f
	f2.Verses = []string{"بیت اول (ویرایش‌شده)", "بیت دوم"}
	f2.ContentHash = canonicalHash(f2.Title, f2.Verses)
	changed, _, err = s.UpsertAll(ctx, map[string]Fortune{f2.ID: f2})
	if err != nil {
		t.Fatalf("UpsertAll (changed): %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 changed record after a verse edit, got %d", len(changed))
	}
}

func TestGetAllAndCountPreserveOrderAndPersianText(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)

	// Map keys must be each Fortune's own ID (bson "_id") — UpsertAll's
	// filter matches on the map key, so a mismatched key (e.g. one derived
	// differently than fixtureFortune's "ganjoor-"+title ID) makes Mongo
	// see the upsert as trying to change an immutable _id.
	second := fixtureFortune(2, "دوم", []string{"صلاحِ کار کجا و منِ خراب کجا؟"})
	first := fixtureFortune(1, "اول", []string{"الا یا ایها الساقی ادر کأسا و ناولها"})
	items := map[string]Fortune{
		second.ID: second,
		first.ID:  first,
	}
	if _, _, err := s.UpsertAll(ctx, items); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}

	n, err := s.Count(ctx)
	if err != nil || n != 2 {
		t.Fatalf("Count = %d, %v; want 2, nil", n, err)
	}

	got, ok, err := s.Get(ctx, first.ID)
	if err != nil || !ok {
		t.Fatalf("Get(%q) = %v, %v, %v", first.ID, got, ok, err)
	}
	if got.Verses[0] != "الا یا ایها الساقی ادر کأسا و ناولها" {
		t.Fatalf("Persian text was not preserved through Mongo round trip: %q", got.Verses[0])
	}

	_, ok, err = s.Get(ctx, "nope")
	if err != nil || ok {
		t.Fatalf("Get(nope) should be not-found, got ok=%v err=%v", ok, err)
	}

	all, err := s.All(ctx)
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("expected 2 fortunes, got %d", len(all))
	}
	if all[0].Order != 1 || all[1].Order != 2 {
		t.Fatalf("expected All() sorted by Order ascending, got orders %d, %d", all[0].Order, all[1].Order)
	}
}

func TestGetOmitsMissingInterpretation(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	f := fixtureFortune(1, "1", []string{"بیت اول"})
	if _, _, err := s.UpsertAll(ctx, map[string]Fortune{f.ID: f}); err != nil {
		t.Fatalf("UpsertAll: %v", err)
	}
	got, ok, err := s.Get(ctx, f.ID)
	if err != nil || !ok {
		t.Fatalf("Get: %v, %v, %v", got, ok, err)
	}
	if got.Interpretation != nil {
		t.Fatalf("expected no interpretation for a corpus entry with none set, got %+v", got.Interpretation)
	}
}
