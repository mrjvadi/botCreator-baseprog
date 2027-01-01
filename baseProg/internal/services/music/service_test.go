package music

import (
	"context"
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
	base := Filter{Query: "song", Artist: "Fixture", Label: "Label", ISRC: "USFX10000001", Country: "US", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2}
	key := listCacheKey("search", base)
	variants := []Filter{
		{Query: "other", Artist: "Fixture", Label: "Label", ISRC: "USFX10000001", Country: "US", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
		{Query: "song", Artist: "Other", Label: "Label", ISRC: "USFX10000001", Country: "US", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
		{Query: "song", Artist: "Fixture", Label: "Other", ISRC: "USFX10000001", Country: "US", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
		{Query: "song", Artist: "Fixture", Label: "Label", ISRC: "OTHER0000000", Country: "US", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
		{Query: "song", Artist: "Fixture", Label: "Label", ISRC: "USFX10000001", Country: "IR", Language: "eng", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
		{Query: "song", Artist: "Fixture", Label: "Label", ISRC: "USFX10000001", Country: "US", Language: "fas", From: "2026-01-01", To: "2026-12-31", Limit: 10, Skip: 2},
	}
	for _, variant := range variants {
		if listCacheKey("search", variant) == key {
			t.Fatalf("cache collision for %+v", variant)
		}
	}
	if listCacheKey("latest", base) == listCacheKey("search", base) {
		t.Fatal("expected different endpoints to produce different cache keys")
	}
}

func TestListUsesOnlyLocalCache(t *testing.T) {
	ctx := context.Background()
	cache := testCache(t)
	svc := &Service{cache: cache}
	f := Filter{Query: "offline", Limit: 10}
	planted := []byte(`{"count":1,"releases":[{"id":"11111111-1111-1111-1111-111111111111"}]}`)
	if err := cache.Set(ctx, listCacheKey("search", f), planted, cacheTTL).Err(); err != nil {
		t.Fatal(err)
	}
	got, err := svc.search(ctx, []byte(`{"q":"offline","limit":"10"}`))
	if err != nil || string(got) != string(planted) {
		t.Fatalf("search=%s err=%v", got, err)
	}
}

func TestLatestAndSearchReturnReleaseSummaries(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	release := Release{
		ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture Album",
		ArtistCreditsJSON: `[{"name":"Fixture Artist"}]`, ArtistNames: "Fixture Artist",
		Date: "2026-12-02", Country: "US", Language: "eng", LabelNames: "Fixture Label",
		Status: "Official", TrackIDsJSON: `["33333333-3333-3333-3333-333333333333"]`,
		CoverArtURL: "https://coverartarchive.org/release/11111111-1111-1111-1111-111111111111/front",
		Source:      "musicbrainz",
	}
	if _, _, err := store.UpsertReleases(ctx, map[string]Release{release.ID: release}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	for name, call := range map[string]func(context.Context, []byte) ([]byte, error){"latest": svc.latest, "search": svc.search} {
		b, err := call(ctx, []byte(`{"country":"US","limit":"10"}`))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(string(b), "Fixture Album") {
			t.Fatalf("%s missing release: %s", name, b)
		}
		if strings.Contains(string(b), "artist_credits_json") || strings.Contains(string(b), "track_ids_json") {
			t.Fatalf("%s leaked full-release-only fields: %s", name, b)
		}
	}
}

func TestReleaseReturnsFullReleaseAndTracks(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	trackID := "33333333-3333-3333-3333-333333333333"
	release := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture Album", TrackIDsJSON: `["` + trackID + `"]`, Source: "musicbrainz"}
	if _, _, err := store.UpsertReleases(ctx, map[string]Release{release.ID: release}); err != nil {
		t.Fatal(err)
	}
	track := Recording{ID: trackID, Title: "Track One", Source: "musicbrainz"}
	if err := store.UpsertRecordings(ctx, map[string]Recording{trackID: track}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	b, err := svc.release(ctx, []byte(`{"id":"`+release.ID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "Fixture Album") || !strings.Contains(string(b), "Track One") {
		t.Fatalf("release response missing data: %s", b)
	}
}

func TestReleaseNotFound(t *testing.T) {
	svc := &Service{store: newTestStore(t)}
	if _, err := svc.release(context.Background(), []byte(`{"id":"11111111-1111-1111-1111-111111111111"}`)); err == nil {
		t.Fatal("expected not-found error")
	}
}

func TestRecordingHandler(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	rec := Recording{ID: "33333333-3333-3333-3333-333333333333", Title: "Fixture Track", Source: "musicbrainz"}
	if err := store.UpsertRecordings(ctx, map[string]Recording{rec.ID: rec}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	b, err := svc.recording(ctx, []byte(`{"id":"`+rec.ID+`"}`))
	if err != nil || !strings.Contains(string(b), "Fixture Track") {
		t.Fatalf("recording=%s err=%v", b, err)
	}
	if _, err := svc.recording(ctx, []byte(`{"id":"44444444-4444-4444-4444-444444444444"}`)); err == nil {
		t.Fatal("expected not-found for unknown recording")
	}
}

func TestArtistHandler(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	artist := Artist{ID: "22222222-2222-2222-2222-222222222222", Name: "Fixture Artist", Source: "musicbrainz"}
	if err := store.UpsertArtists(ctx, map[string]Artist{artist.ID: artist}); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	b, err := svc.artist(ctx, []byte(`{"id":"`+artist.ID+`"}`))
	if err != nil || !strings.Contains(string(b), "Fixture Artist") {
		t.Fatalf("artist=%s err=%v", b, err)
	}
	if _, err := svc.artist(ctx, []byte(`{"id":"44444444-4444-4444-4444-444444444444"}`)); err == nil {
		t.Fatal("expected not-found for unknown artist")
	}
}

func TestChangesHandler(t *testing.T) {
	ctx := context.Background()
	store := newTestStore(t)
	release := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture Album", Source: "musicbrainz"}
	if err := store.RecordChanges(ctx, map[string]Release{release.ID: release}, nil); err != nil {
		t.Fatal(err)
	}
	svc := &Service{store: store}
	b, err := svc.changes(ctx, []byte(`{"limit":"10"}`))
	if err != nil || !strings.Contains(string(b), "Fixture Album") {
		t.Fatalf("changes=%s err=%v", b, err)
	}
	if _, err := svc.changes(ctx, []byte(`{"limit":"-1"}`)); err == nil {
		t.Fatal("expected error for negative limit")
	}
}

func TestListValidatesPaginationCountryAndDate(t *testing.T) {
	svc := &Service{}
	for _, req := range []string{
		`{"limit":-1}`,
		`{"skip":"-1"}`,
		`{"country":"USA"}`,
		`{"from":"not-a-date"}`,
		`{"to":"2026-13-40"}`,
	} {
		if _, err := svc.search(context.Background(), []byte(req)); err == nil {
			t.Fatalf("accepted invalid request %s", req)
		}
	}
}

func TestListCapsLimitAt200(t *testing.T) {
	body, err := parseList([]byte(`{"limit":"999"}`))
	if err != nil {
		t.Fatal(err)
	}
	if body.filter().Limit != 200 {
		t.Fatalf("expected limit capped at 200, got %d", body.filter().Limit)
	}
}

func TestParseMBIDValidatesIDs(t *testing.T) {
	if _, err := parseMBID([]byte(`{}`)); err == nil {
		t.Fatal("expected error for missing id")
	}
	if _, err := parseMBID([]byte(`{"id":"not-an-mbid"}`)); err == nil {
		t.Fatal("expected error for invalid mbid")
	}
	id, err := parseMBID([]byte(`{"id":"11111111-1111-1111-1111-111111111111"}`))
	if err != nil || id != "11111111-1111-1111-1111-111111111111" {
		t.Fatalf("id=%q err=%v", id, err)
	}
}
