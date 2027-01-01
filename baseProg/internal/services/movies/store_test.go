package movies

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var movieMongoOnce sync.Once
var movieMongoClient *mongo.Client
var movieMongoErr error

func testMongo(t *testing.T) *mongo.Client {
	t.Helper()
	movieMongoOnce.Do(func() {
		raw := os.Getenv("MONGO_TEST_URL")
		if raw == "" {
			raw = "mongodb://127.0.0.1:27018"
		}
		client, err := mongo.Connect(options.Client().ApplyURI(raw))
		if err != nil {
			movieMongoErr = err
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx, nil); err != nil {
			movieMongoErr = err
			return
		}
		movieMongoClient = client
	})
	if movieMongoErr != nil {
		t.Skipf("mongo not reachable: %v", movieMongoErr)
	}
	return movieMongoClient
}
func newTestStore(t *testing.T) *Store {
	t.Helper()
	name := "movies_" + strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db := testMongo(t).Database(name)
	t.Cleanup(func() { db.Drop(context.Background()) })
	store, err := NewStore(context.Background(), db)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func TestUpsertAllDetectsSemanticChanges(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	base := Movie{ID: 1, Title: "One", Source: "tmdb", SourceFetchedAt: time.Now(), UpdatedAt: time.Now()}
	changed, _, err := s.UpsertAll(ctx, map[int64]Movie{1: base})
	if err != nil || len(changed) != 1 {
		t.Fatalf("first changed=%v err=%v", changed, err)
	}
	same := base
	same.SourceFetchedAt = same.SourceFetchedAt.Add(time.Hour)
	same.UpdatedAt = same.UpdatedAt.Add(time.Hour)
	changed, _, err = s.UpsertAll(ctx, map[int64]Movie{1: same})
	if err != nil || len(changed) != 0 {
		t.Fatalf("timestamp-only update changed=%v err=%v", changed, err)
	}
	same.Title = "Updated"
	changed, _, err = s.UpsertAll(ctx, map[int64]Movie{1: same})
	if err != nil || len(changed) != 1 {
		t.Fatalf("content update changed=%v err=%v", changed, err)
	}
}

func TestStoreQueryFiltersAndProjection(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, _, err := s.UpsertAll(ctx, map[int64]Movie{1: {ID: 1, Title: "World Film", Overview: "large overview", ReleaseDate: "2027-01-02", Language: "en-US", Region: "US", GenreTokens: "Drama", CastTokens: "Actor Name", Upcoming: true, Source: "tmdb"}, 2: {ID: 2, Title: "Other", ReleaseDate: "2025-01-01", Language: "fa-IR", Region: "IR", Source: "tmdb"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Query(ctx, Filter{Region: "US", Language: "en-US", Genre: "Drama", Person: "Actor", Year: "2027", Mode: "upcoming", Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != 1 {
		t.Fatalf("Query=%+v err=%v", got, err)
	}
}

func TestModeResetsMoviesMissingFromSnapshot(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, _, err := s.UpsertAll(ctx, map[int64]Movie{1: {ID: 1, Title: "Old trend", Trending: true, Upcoming: true, Source: "tmdb"}, 2: {ID: 2, Title: "Still present", Trending: true, Source: "tmdb"}})
	if err != nil {
		t.Fatal(err)
	}
	resets, err := s.ModeResets(ctx, map[int64]Movie{2: {ID: 2, Title: "Still present", Trending: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(resets) != 1 || resets[1].Trending || resets[1].Upcoming || resets[1].NowPlaying {
		t.Fatalf("unexpected resets: %+v", resets)
	}
}
