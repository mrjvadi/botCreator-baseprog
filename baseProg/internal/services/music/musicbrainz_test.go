package music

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

func testMB(server *httptest.Server) *musicBrainzClient {
	return &musicBrainzClient{baseURL: server.URL, userAgent: "fixture-agent/1.0 (+test)", http: server.Client(), maxPages: 1, minInterval: time.Millisecond, retryBase: time.Millisecond}
}

const releaseFixture = `{"id":"11111111-1111-1111-1111-111111111111","title":"Fixture Album","date":"2026-08-05","country":"US","status":"Official","text-representation":{"language":"eng"},"artist-credit":[{"name":"Fixture Artist","artist":{"id":"22222222-2222-2222-2222-222222222222","name":"Fixture Artist","sort-name":"Artist, Fixture","country":"US","type":"Person"}}],"label-info":[{"label":{"name":"Fixture Label"}}],"media":[{"tracks":[{"recording":{"id":"33333333-3333-3333-3333-333333333333","title":"Track One","length":180000,"isrcs":["USFX10000001"],"artist-credit":[{"name":"Fixture Artist","artist":{"id":"22222222-2222-2222-2222-222222222222","name":"Fixture Artist"}}]}}]}]}`

func TestGetJSONRequiresUserAgent(t *testing.T) {
	c := testMB(httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	c.userAgent = ""
	var out any
	if err := c.getJSON(context.Background(), "/x", url.Values{}, &out); err == nil {
		t.Fatal("expected error for missing user agent")
	}
}

func TestGetJSONSendsUserAgentAndThrottles(t *testing.T) {
	var calls atomic.Int32
	var lastUA atomic.Value
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		lastUA.Store(r.Header.Get("User-Agent"))
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	c := testMB(server)
	c.minInterval = 20 * time.Millisecond
	var out struct {
		OK bool `json:"ok"`
	}
	start := time.Now()
	if err := c.getJSON(context.Background(), "/a", url.Values{}, &out); err != nil {
		t.Fatal(err)
	}
	if err := c.getJSON(context.Background(), "/b", url.Values{}, &out); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 20*time.Millisecond {
		t.Fatalf("requests were not throttled: elapsed=%v", elapsed)
	}
	if got := lastUA.Load().(string); got != "fixture-agent/1.0 (+test)" {
		t.Fatalf("User-Agent=%q", got)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestGetJSONRetries429AndRetryAfter(t *testing.T) {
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
	c := testMB(server)
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.getJSON(context.Background(), "/retry", url.Values{}, &out); err != nil || !out.OK {
		t.Fatalf("getJSON=%+v err=%v", out, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestGetJSONRetries5xxThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	c := testMB(server)
	var out struct {
		OK bool `json:"ok"`
	}
	if err := c.getJSON(context.Background(), "/busy", url.Values{}, &out); err != nil || !out.OK {
		t.Fatalf("getJSON=%+v err=%v", out, err)
	}
}

func TestGetJSONRejects4xxWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	c := testMB(server)
	var out any
	if err := c.getJSON(context.Background(), "/bad", url.Values{}, &out); err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, expected no retry on 4xx", calls.Load())
	}
}

func TestGetJSONRejectsMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"broken"`)) }))
	defer server.Close()
	var out any
	if err := testMB(server).getJSON(context.Background(), "/malformed", url.Values{}, &out); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestFetchWindowPaginatesAndNormalizes(t *testing.T) {
	var searchCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/release" && !strings.Contains(r.URL.RawQuery, "offset=100"):
			searchCalls.Add(1)
			if q := r.URL.Query().Get("query"); !strings.Contains(q, "date:[2026-08-01 TO 2026-08-05]") {
				t.Errorf("unexpected query: %s", q)
			}
			w.Write([]byte(`{"release-count":150,"releases":[{"id":"11111111-1111-1111-1111-111111111111"}]}`))
		case r.URL.Path == "/release" && strings.Contains(r.URL.RawQuery, "offset=100"):
			searchCalls.Add(1)
			w.Write([]byte(`{"release-count":150,"releases":[]}`))
		case strings.HasPrefix(r.URL.Path, "/release/11111111"):
			w.Write([]byte(releaseFixture))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	c := testMB(server)
	c.maxPages = 2
	batch, err := c.FetchWindow(context.Background(), time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("FetchWindow: %v", err)
	}
	if searchCalls.Load() != 2 {
		t.Fatalf("expected 2 pages fetched, got %d", searchCalls.Load())
	}
	release, ok := batch.Releases["11111111-1111-1111-1111-111111111111"]
	if !ok || release.Title != "Fixture Album" || release.Date != "2026-08-05" || release.LabelNames != "Fixture Label" {
		t.Fatalf("unexpected release: %+v", release)
	}
	if _, ok := batch.Recordings["33333333-3333-3333-3333-333333333333"]; !ok {
		t.Fatal("expected recording in batch")
	}
	if _, ok := batch.Artists["22222222-2222-2222-2222-222222222222"]; !ok {
		t.Fatal("expected artist in batch")
	}
}

func TestFetchWindowStopsWhenPageEmpty(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"release-count":1,"releases":[]}`))
	}))
	defer server.Close()
	c := testMB(server)
	c.maxPages = 5
	if _, err := c.FetchWindow(context.Background(), time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected pagination to stop after count satisfied, calls=%d", calls.Load())
	}
}

func TestFetchWindowSkipsMalformedRelease(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/release":
			w.Write([]byte(`{"release-count":1,"releases":[{"id":"not-a-valid-mbid"}]}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	batch, err := testMB(server).FetchWindow(context.Background(), time.Now(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Releases) != 0 {
		t.Fatalf("expected malformed MBID to be skipped, got %+v", batch.Releases)
	}
}

func TestFetchWindowSkipsReleaseWithFailedDetailFetch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/release":
			w.Write([]byte(`{"release-count":1,"releases":[{"id":"11111111-1111-1111-1111-111111111111"}]}`))
		default:
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()
	batch, err := testMB(server).FetchWindow(context.Background(), time.Now(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Releases) != 0 {
		t.Fatalf("expected release with failed detail fetch to be skipped, got %+v", batch.Releases)
	}
}

func TestFetchWindowAppliesReleaseScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/release" {
			if q := r.URL.Query().Get("query"); !strings.Contains(q, "AND (label:\"Fixture Label\")") {
				t.Errorf("scope not applied: %s", q)
			}
			w.Write([]byte(`{"release-count":0,"releases":[]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	c := testMB(server)
	c.releaseScope = `label:"Fixture Label"`
	if _, err := c.FetchWindow(context.Background(), time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeDate(t *testing.T) {
	cases := map[string]string{"2026-08-05": "2026-08-05", "2026-08": "2026-08", "2026": "2026", "not-a-date": "", "": ""}
	for in, want := range cases {
		if got := normalizeDate(in); got != want {
			t.Errorf("normalizeDate(%q)=%q want %q", in, got, want)
		}
	}
}

func TestNormalizeReleaseRejectsInvalidMBIDOrEmptyTitle(t *testing.T) {
	b := &Batch{Releases: map[string]Release{}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}
	normalizeRelease(mbRelease{ID: "not-an-mbid", Title: "X"}, b)
	normalizeRelease(mbRelease{ID: "11111111-1111-1111-1111-111111111111", Title: ""}, b)
	if len(b.Releases) != 0 {
		t.Fatalf("expected no releases, got %+v", b.Releases)
	}
}

func TestAttachCoverArtIsBestEffort(t *testing.T) {
	c := &musicBrainzClient{coverArt: nil}
	b := &Batch{Releases: map[string]Release{"11111111-1111-1111-1111-111111111111": {ID: "11111111-1111-1111-1111-111111111111"}}}
	c.attachCoverArt(context.Background(), b, "11111111-1111-1111-1111-111111111111")
	if b.Releases["11111111-1111-1111-1111-111111111111"].CoverArtURL != "" {
		t.Fatal("expected no cover art URL without a client")
	}
}
