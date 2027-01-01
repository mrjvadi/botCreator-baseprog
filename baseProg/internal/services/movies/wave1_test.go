package movies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWave1ImagePathValidation(t *testing.T) {
	if validImagePath("/abc.jpg") != "/abc.jpg" {
		t.Fatal("valid path rejected")
	}
	for _, bad := range []string{"javascript:alert(1)", "//evil.com/x.jpg", "/../x.jpg", "https://evil.com/x.jpg", "/x@y.jpg"} {
		if validImagePath(bad) != "" {
			t.Fatalf("bad path accepted %q", bad)
		}
	}
}

func TestWave1ChangedPageCapIncomplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"page":1,"total_pages":9,"results":[]}`))
	}))
	defer server.Close()
	c := &tmdbClient{baseURL: server.URL, token: "fixture", http: server.Client(), pageLimit: 1, retryBase: time.Millisecond}
	if _, err := c.Changed(context.Background(), time.Now(), time.Now()); err == nil {
		t.Fatal("changes truncation reported success")
	}
	c.baseURL = "https://api.themoviedb.org.evil.com/3"
	if _, err := c.Changed(context.Background(), time.Now(), time.Now()); err == nil {
		t.Fatal("unknown host accepted (token would leak)")
	}
}

func TestWave1LatestExcludesFuture(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	past := Movie{ID: 1, Title: "Past", ReleaseDate: "2020-01-01", Source: "tmdb"}
	future := Movie{ID: 2, Title: "Future", ReleaseDate: "2999-01-01", Source: "tmdb"}
	if _, _, err := store.UpsertAll(ctx, map[int64]Movie{1: past, 2: future}); err != nil {
		t.Fatal(err)
	}
	latest, err := store.Query(ctx, Filter{Mode: "latest", Limit: 10})
	if err != nil || len(latest) != 1 || latest[0].ID != 1 {
		t.Fatalf("latest=%v err=%v", latest, err)
	}
	search, err := store.Query(ctx, Filter{Limit: 10})
	if err != nil || len(search) != 2 {
		t.Fatalf("search=%v err=%v", search, err)
	}
}

func TestWave1RecordMeasurement(t *testing.T) {
	overview := strings.Repeat("overview ", 1000)
	credits := strings.Repeat(`{"id":1,"name":"actor"},`, 200)
	before, _ := bson.Marshal(map[string]any{"_id": int64(1), "title": "A", "overview": overview, "credits_json": credits,
		"poster_path": "/poster.jpg", "poster_url": "https://image.tmdb.org/t/p/original/poster.jpg",
		"backdrop_path": "/backdrop.jpg", "backdrop_url": "https://image.tmdb.org/t/p/original/backdrop.jpg", "source": "tmdb"})
	m := Movie{ID: 1, Title: "A", Overview: overview, CreditsJSON: credits, PosterPath: "/poster.jpg", PosterURL: "https://image.tmdb.org/t/p/original/poster.jpg", BackdropPath: "/backdrop.jpg", BackdropURL: "https://image.tmdb.org/t/p/original/backdrop.jpg", Source: "tmdb"}
	after, _ := bson.Marshal(m)
	t.Logf("movie record before=%d bytes after=%d bytes saving=%d", len(before), len(after), len(before)-len(after))
	if len(after) >= len(before) {
		t.Fatal("URL dedup did not shrink BSON")
	}
	if strings.Contains(string(after), "poster_url") {
		t.Fatal("poster_url still stored")
	}
}
