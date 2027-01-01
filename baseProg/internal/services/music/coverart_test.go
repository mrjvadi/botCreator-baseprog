package music

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func testCAA(server *httptest.Server) *coverArtClient {
	return &coverArtClient{baseURL: server.URL, userAgent: "fixture-agent/1.0 (+test)", http: server.Client(), retryBase: time.Millisecond}
}

const validMBID = "11111111-1111-1111-1111-111111111111"

func TestFrontArtRejectsInvalidMBID(t *testing.T) {
	c := testCAA(httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})))
	if _, err := c.FrontArt(context.Background(), "not-an-mbid"); err == nil {
		t.Fatal("expected error for invalid MBID")
	}
}

func TestFrontArtReturns404AsNoErrorNoArt(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	ref, err := testCAA(server).FrontArt(context.Background(), validMBID)
	if err != nil {
		t.Fatalf("expected nil error for 404, got %v", err)
	}
	if ref.URL != "" || ref.ThumbnailURL != "" {
		t.Fatalf("expected empty ref, got %+v", ref)
	}
}

func TestFrontArtNormalizesFrontImageAndThumbnail(t *testing.T) {
	var gotUA string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		if r.URL.Path != "/release/"+validMBID {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Write([]byte(`{"images":[{"types":["Back"],"front":false,"back":true,"approved":true,"image":"https://coverartarchive.org/back.jpg"},{"types":["Front"],"front":true,"back":false,"approved":true,"image":"https://coverartarchive.org/front.jpg","thumbnails":{"small":"https://coverartarchive.org/front-250.jpg","large":"https://coverartarchive.org/front-500.jpg"}}]}`))
	}))
	defer server.Close()
	ref, err := testCAA(server).FrontArt(context.Background(), validMBID)
	if err != nil {
		t.Fatal(err)
	}
	if ref.URL != "https://coverartarchive.org/front.jpg" || ref.ThumbnailURL != "https://coverartarchive.org/front-250.jpg" {
		t.Fatalf("unexpected ref: %+v", ref)
	}
	if gotUA != "fixture-agent/1.0 (+test)" {
		t.Fatalf("User-Agent=%q", gotUA)
	}
}

func TestFrontArtFallsBackToFirstApprovedWhenNoFrontFlagged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"images":[{"types":["Other"],"front":false,"back":false,"approved":true,"image":"https://coverartarchive.org/other.jpg"}]}`))
	}))
	defer server.Close()
	ref, err := testCAA(server).FrontArt(context.Background(), validMBID)
	if err != nil {
		t.Fatal(err)
	}
	if ref.URL != "https://coverartarchive.org/other.jpg" {
		t.Fatalf("unexpected ref: %+v", ref)
	}
}

func TestFrontArtRetries429AndDecodes(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"images":[]}`))
	}))
	defer server.Close()
	ref, err := testCAA(server).FrontArt(context.Background(), validMBID)
	if err != nil {
		t.Fatal(err)
	}
	if ref.URL != "" {
		t.Fatalf("expected empty ref for no images, got %+v", ref)
	}
	if calls.Load() != 2 {
		t.Fatalf("calls=%d", calls.Load())
	}
}

func TestFrontArtRejectsMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"images"`)) }))
	defer server.Close()
	if _, err := testCAA(server).FrontArt(context.Background(), validMBID); err == nil {
		t.Fatal("malformed JSON accepted")
	}
}

func TestFrontArtRejects4xxWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	if _, err := testCAA(server).FrontArt(context.Background(), validMBID); err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls=%d, expected no retry on 4xx", calls.Load())
	}
}
