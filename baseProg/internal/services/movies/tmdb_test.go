package movies

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testTMDB(server *httptest.Server) *tmdbClient {
	return &tmdbClient{baseURL: server.URL, token: "fixture-token", region: "US", language: "en-US", http: server.Client(), pageLimit: 1, retryBase: time.Millisecond}
}

func TestTMDBSnapshotAuthFlagsAndDetails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer fixture-token" {
			t.Errorf("authorization=%q", got)
		}
		if strings.HasPrefix(r.URL.Path, "/movie/42") {
			w.Write([]byte(`{"id":42,"title":"Fixture Movie","original_title":"Original","overview":"Synthetic overview","release_date":"2026-08-05","original_language":"en","popularity":10,"vote_average":7.5,"vote_count":20,"poster_path":"/poster.jpg","status":"Released","genres":[{"id":2,"name":"Drama"}],"credits":{"cast":[{"id":5,"name":"Actor"}],"crew":[{"id":6,"name":"Director","job":"Director"}]}}`))
			return
		}
		w.Write([]byte(`{"page":1,"total_pages":1,"results":[{"id":42,"title":"Fixture Movie","release_date":"2026-08-05","original_language":"en"}]}`))
	}))
	defer server.Close()
	movies, _, err := testTMDB(server).Snapshot(context.Background())
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	m := movies[42]
	if !m.Trending || !m.Upcoming || !m.NowPlaying || m.Status != "Released" || m.GenreTokens != "Drama" || !strings.Contains(m.CastTokens, "Actor") {
		t.Fatalf("unexpected movie: %+v", m)
	}
}

func TestTMDBRetries429AndDecodes(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	var out struct {
		OK bool `json:"ok"`
	}
	if err := testTMDB(server).getJSON(context.Background(), "/retry", url.Values{}, &out); err != nil || !out.OK {
		t.Fatalf("getJSON=%+v err=%v", out, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestTMDBRejectsMalformedJSONAndInvalidDates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"broken"`)) }))
	defer server.Close()
	var out any
	if err := testTMDB(server).getJSON(context.Background(), "/bad", nil, &out); err == nil {
		t.Fatal("malformed JSON accepted")
	}
	if got := normalizeDate("not-a-date"); got != "" {
		t.Fatalf("normalizeDate=%q", got)
	}
}

func TestTMDBChangedUsesOverlapDatesAndRejectsBadDetail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/movie/changes" {
			if r.URL.Query().Get("start_date") != "2026-08-01" || r.URL.Query().Get("end_date") != "2026-08-05" {
				t.Errorf("dates=%s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"page":1,"total_pages":1,"results":[{"id":9}]}`))
			return
		}
		w.Write([]byte(`{"id":0,"title":""}`))
	}))
	defer server.Close()
	_, err := testTMDB(server).Changed(context.Background(), time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("malformed detail accepted")
	}
}
