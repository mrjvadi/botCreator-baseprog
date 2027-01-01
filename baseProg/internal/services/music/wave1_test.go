package music

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWave1QuoteAndISRC(t *testing.T) {
	for _, in := range []string{"a|b", "^x", "{1,}", ".*", "a$b"} {
		if got := quote(in); !strings.Contains(got, `\`) {
			t.Fatalf("quote(%q)=%q not escaped", in, got)
		}
	}
	if normalizeISRC("us-rc1-23-00001") != "USRC12300001" {
		t.Fatal("isrc normalize")
	}
}

func TestWave1NormalizeOrderJoinPhraseAndRecordingMerge(t *testing.T) {
	batch := Batch{Releases: map[string]Release{}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}
	rel := mbRelease{ID: "11111111-1111-1111-1111-111111111111", Title: "A"}
	rel.ArtistCredit = []mbCredit{
		{Name: "Zed", JoinPhrase: " feat. ", Artist: mbArtist{ID: "22222222-2222-2222-2222-222222222222", Name: "Zed"}},
		{Name: "Ann", Artist: mbArtist{ID: "33333333-3333-3333-3333-333333333333", Name: "Ann"}},
	}
	rel.Media = append(rel.Media, struct {
		Position int `json:"position"`
		Tracks   []struct {
			Position  int         `json:"position"`
			Recording mbRecording `json:"recording"`
		} `json:"tracks"`
	}{Position: 1})
	rel.Media[0].Tracks = append(rel.Media[0].Tracks,
		struct {
			Position  int         `json:"position"`
			Recording mbRecording `json:"recording"`
		}{Position: 2, Recording: mbRecording{ID: "44444444-4444-4444-4444-444444444444", Title: "Second", Length: -5}},
		struct {
			Position  int         `json:"position"`
			Recording mbRecording `json:"recording"`
		}{Position: 1, Recording: mbRecording{ID: "55555555-5555-5555-5555-555555555555", Title: "First", ISRCs: []string{"us-rc1-23-00001"}}},
	)
	normalizeRelease(rel, &batch)
	got := batch.Releases[rel.ID]
	if !strings.HasPrefix(got.ArtistNames, "Zed") || !strings.Contains(got.ArtistCreditsJSON, "feat.") {
		t.Fatalf("credit order/joinphrase lost: %+v", got)
	}
	if !strings.HasPrefix(got.TrackIDsJSON, `["5555`) {
		t.Fatalf("track order lost: %s", got.TrackIDsJSON)
	}
	if batch.Recordings["44444444-4444-4444-4444-444444444444"].DurationMS != 0 {
		t.Fatal("negative duration kept")
	}
	rel2 := rel
	rel2.ID = "66666666-6666-6666-6666-666666666666"
	normalizeRelease(rel2, &batch)
	rec := batch.Recordings["55555555-5555-5555-5555-555555555555"]
	if !strings.Contains(rec.ReleaseMBIDsJSON, rel.ID) || !strings.Contains(rec.ReleaseMBIDsJSON, rel2.ID) {
		t.Fatalf("recording releases not merged: %s", rec.ReleaseMBIDsJSON)
	}
	if rec.ISRCsJSON != `["USRC12300001"]` {
		t.Fatalf("isrc stored unnormalized: %s", rec.ISRCsJSON)
	}
}

func TestWave1FetchWindowIncomplete(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"release-count":250,"releases":[]}`))
	}))
	defer server.Close()
	c := &musicBrainzClient{baseURL: server.URL, userAgent: "test", http: server.Client(), maxPages: 1, retryBase: time.Millisecond}
	if _, err := c.FetchWindow(context.Background(), time.Now(), time.Now()); err == nil {
		t.Fatal("page cap truncation reported success")
	}
	c.baseURL = "https://musicbrainz.org.evil.com/ws/2"
	if _, err := c.FetchWindow(context.Background(), time.Now(), time.Now()); err == nil {
		t.Fatal("unknown host accepted")
	}
}

func TestWave1RecordMeasurement(t *testing.T) {
	credits := strings.Repeat(`{"name":"artist","artist":{"id":"x"}},`, 50)
	before, _ := bson.Marshal(map[string]any{"_id": "x", "title": "A", "artist_credits_json": credits, "artist_names": strings.Repeat("artist ", 50), "track_ids_json": strings.Repeat(`"track",`, 100), "cover_art_url": "https://coverartarchive.org/release/x/front-250.jpg", "source": "musicbrainz", "updated_at": time.Time{}})
	after, _ := bson.Marshal(Release{ID: "x", Title: "A", ArtistCreditsJSON: credits, ArtistNames: strings.Repeat("artist ", 50), TrackIDsJSON: strings.Repeat(`"track",`, 100), CoverArtURL: "https://coverartarchive.org/release/x/front-250.jpg", Source: "musicbrainz"})
	t.Logf("music release record before=%d bytes after=%d bytes", len(before), len(after))
	if len(after) == 0 {
		t.Fatal("empty record")
	}
}
