package music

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

var musicMongoOnce sync.Once
var musicMongoClient *mongo.Client
var musicMongoErr error

func testMongo(t *testing.T) *mongo.Client {
	t.Helper()
	musicMongoOnce.Do(func() {
		raw := os.Getenv("MONGO_TEST_URL")
		if raw == "" {
			raw = "mongodb://127.0.0.1:27018"
		}
		client, err := mongo.Connect(options.Client().ApplyURI(raw))
		if err != nil {
			musicMongoErr = err
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx, nil); err != nil {
			musicMongoErr = err
			return
		}
		musicMongoClient = client
	})
	if musicMongoErr != nil {
		t.Skipf("mongo not reachable: %v", musicMongoErr)
	}
	return musicMongoClient
}
func newTestStore(t *testing.T) *Store {
	t.Helper()
	name := "music_" + strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db := testMongo(t).Database(name)
	t.Cleanup(func() { db.Drop(context.Background()) })
	store, err := NewStore(context.Background(), db)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func TestUpsertReleasesDetectsNewUnchangedAndChanged(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	base := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture", Source: "musicbrainz", UpdatedAt: time.Now()}
	changed, _, err := s.UpsertReleases(ctx, map[string]Release{base.ID: base})
	if err != nil || len(changed) != 1 {
		t.Fatalf("first upsert changed=%v err=%v", changed, err)
	}
	same := base
	same.UpdatedAt = same.UpdatedAt.Add(time.Hour)
	changed, _, err = s.UpsertReleases(ctx, map[string]Release{same.ID: same})
	if err != nil || len(changed) != 0 {
		t.Fatalf("timestamp-only update changed=%v err=%v", changed, err)
	}
	same.Title = "Updated Title"
	changed, _, err = s.UpsertReleases(ctx, map[string]Release{same.ID: same})
	if err != nil || len(changed) != 1 {
		t.Fatalf("content update changed=%v err=%v", changed, err)
	}
}

func TestUpsertReleasesDeduplicatesByMBID(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	id := "11111111-1111-1111-1111-111111111111"
	if _, _, err := s.UpsertReleases(ctx, map[string]Release{id: {ID: id, Title: "A", Source: "musicbrainz"}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertReleases(ctx, map[string]Release{id: {ID: id, Title: "B", Source: "musicbrainz"}}); err != nil {
		t.Fatal(err)
	}
	item, ok, err := s.GetRelease(ctx, id)
	if err != nil || !ok || item.Title != "B" {
		t.Fatalf("expected single deduplicated doc with latest title, got %+v ok=%v err=%v", item, ok, err)
	}
}

func TestGetRecordingAndArtistRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	rec := Recording{ID: "33333333-3333-3333-3333-333333333333", Title: "Track", Source: "musicbrainz"}
	if err := s.UpsertRecordings(ctx, map[string]Recording{rec.ID: rec}); err != nil {
		t.Fatal(err)
	}
	artist := Artist{ID: "22222222-2222-2222-2222-222222222222", Name: "Fixture Artist", Source: "musicbrainz"}
	if err := s.UpsertArtists(ctx, map[string]Artist{artist.ID: artist}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetRecording(ctx, rec.ID)
	if err != nil || !ok || got.Title != "Track" {
		t.Fatalf("GetRecording=%+v ok=%v err=%v", got, ok, err)
	}
	gotArtist, ok, err := s.GetArtist(ctx, artist.ID)
	if err != nil || !ok || gotArtist.Name != "Fixture Artist" {
		t.Fatalf("GetArtist=%+v ok=%v err=%v", gotArtist, ok, err)
	}
	if _, ok, err := s.GetRecording(ctx, "44444444-4444-4444-4444-444444444444"); err != nil || ok {
		t.Fatalf("expected not-found, got ok=%v err=%v", ok, err)
	}
}

func TestGetRecordingsByIDs(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	recs := map[string]Recording{
		"33333333-3333-3333-3333-333333333333": {ID: "33333333-3333-3333-3333-333333333333", Title: "One", Source: "musicbrainz"},
		"44444444-4444-4444-4444-444444444444": {ID: "44444444-4444-4444-4444-444444444444", Title: "Two", Source: "musicbrainz"},
	}
	if err := s.UpsertRecordings(ctx, recs); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetRecordingsByIDs(ctx, []string{"33333333-3333-3333-3333-333333333333", "44444444-4444-4444-4444-444444444444", "missing"})
	if err != nil || len(got) != 2 {
		t.Fatalf("GetRecordingsByIDs=%+v err=%v", got, err)
	}
	if empty, err := s.GetRecordingsByIDs(ctx, nil); err != nil || len(empty) != 0 {
		t.Fatalf("expected empty slice for nil ids, got %+v err=%v", empty, err)
	}
}

func TestQueryReleasesFiltersByArtistCountryLanguageDate(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	_, _, err := s.UpsertReleases(ctx, map[string]Release{
		"11111111-1111-1111-1111-111111111111": {ID: "11111111-1111-1111-1111-111111111111", Title: "World Album", ArtistNames: "Fixture Artist", Date: "2027-01-02", Country: "US", Language: "eng", LabelNames: "Fixture Label", Source: "musicbrainz"},
		"55555555-5555-5555-5555-555555555555": {ID: "55555555-5555-5555-5555-555555555555", Title: "Other Album", ArtistNames: "Someone Else", Date: "2025-01-01", Country: "IR", Language: "fas", Source: "musicbrainz"},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.QueryReleases(ctx, Filter{Artist: "Fixture", Country: "US", Language: "eng", From: "2026-01-01", To: "2027-12-31", Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("QueryReleases=%+v err=%v", got, err)
	}
}

func TestQueryReleasesByISRCUsesRecordingIndex(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	releaseID := "11111111-1111-1111-1111-111111111111"
	if _, _, err := s.UpsertReleases(ctx, map[string]Release{releaseID: {ID: releaseID, Title: "Album", Source: "musicbrainz"}}); err != nil {
		t.Fatal(err)
	}
	rec := Recording{ID: "33333333-3333-3333-3333-333333333333", Title: "Track", ISRCsJSON: `["USFX10000001"]`, ReleaseMBIDsJSON: `["` + releaseID + `"]`, Source: "musicbrainz"}
	if err := s.UpsertRecordings(ctx, map[string]Recording{rec.ID: rec}); err != nil {
		t.Fatal(err)
	}
	got, err := s.QueryReleases(ctx, Filter{ISRC: "USFX10000001", Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != releaseID {
		t.Fatalf("QueryReleases by ISRC=%+v err=%v", got, err)
	}
	none, err := s.QueryReleases(ctx, Filter{ISRC: "NOMATCH0000", Limit: 10})
	if err != nil || len(none) != 0 {
		t.Fatalf("expected no matches, got %+v err=%v", none, err)
	}
}

func TestQueryReleasesCapsLimit(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	items := map[string]Release{}
	for i := 0; i < 5; i++ {
		id := "aaaaaaaa-aaaa-aaaa-aaaa-00000000000" + string(rune('0'+i))
		items[id] = Release{ID: id, Title: "Album", Date: "2026-01-01", Source: "musicbrainz"}
	}
	if _, _, err := s.UpsertReleases(ctx, items); err != nil {
		t.Fatal(err)
	}
	got, err := s.QueryReleases(ctx, Filter{Limit: 300})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 200 {
		t.Fatalf("expected cap at 200, got %d", len(got))
	}
}

func TestRecordChangesAndChangesPagination(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	rel := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Album", Source: "musicbrainz"}
	if err := s.RecordChanges(ctx, map[string]Release{rel.ID: rel}, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordChanges(ctx, map[string]Release{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.Changes(ctx, 10, 0)
	if err != nil || len(got) != 1 || got[0].Release.ID != rel.ID {
		t.Fatalf("Changes=%+v err=%v", got, err)
	}
}

func TestCursorRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := newTestStore(t)
	if _, exists, err := s.Cursor(ctx); err != nil || exists {
		t.Fatalf("expected no cursor initially, exists=%v err=%v", exists, err)
	}
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	if err := s.SetCursor(ctx, now); err != nil {
		t.Fatal(err)
	}
	got, exists, err := s.Cursor(ctx)
	if err != nil || !exists || !got.Equal(now) {
		t.Fatalf("Cursor=%v exists=%v err=%v", got, exists, err)
	}
}
