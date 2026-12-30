package translation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const secretMarker = "SUPER-SECRET-USER-TEXT-do-not-leak-42f9"

func newBuild(method, url string) buildRequestFunc {
	return func(ctx context.Context) (*http.Request, error) {
		return http.NewRequestWithContext(ctx, method, url, nil)
	}
}

func TestProviderHTTPClientRetriesOn5xxThenSucceeds(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&attempts, 1)
		if n < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(secretMarker)) // simulate a provider echoing something sensitive-shaped
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := &providerHTTPClient{http: srv.Client(), retries: 3, retryBase: time.Millisecond, name: "testprovider"}
	var out struct {
		OK bool `json:"ok"`
	}
	err := c.doJSON(context.Background(), newBuild(http.MethodGet, srv.URL), &out)
	if err != nil {
		t.Fatalf("doJSON: %v", err)
	}
	if !out.OK {
		t.Fatal("expected ok=true after retries")
	}
	if atomic.LoadInt32(&attempts) != 3 {
		t.Fatalf("attempts = %d, want 3", attempts)
	}
}

func TestProviderHTTPClientDoesNotRetry4xx(t *testing.T) {
	var attempts int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()

	c := &providerHTTPClient{http: srv.Client(), retries: 3, retryBase: time.Millisecond, name: "testprovider"}
	var out map[string]any
	err := c.doJSON(context.Background(), newBuild(http.MethodGet, srv.URL), &out)
	if err == nil {
		t.Fatal("expected error for 400 response")
	}
	if atomic.LoadInt32(&attempts) != 1 {
		t.Fatalf("attempts = %d, want 1 (no retry on 4xx)", attempts)
	}
}

func TestProviderHTTPClientErrorNeverContainsResponseBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(secretMarker))
	}))
	defer srv.Close()

	c := &providerHTTPClient{http: srv.Client(), retries: 0, retryBase: time.Millisecond, name: "testprovider"}
	var out map[string]any
	err := c.doJSON(context.Background(), newBuild(http.MethodGet, srv.URL), &out)
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Fatalf("error leaked response body: %v", err)
	}
	if !strings.Contains(err.Error(), strconv.Itoa(http.StatusInternalServerError)) {
		t.Fatalf("expected status code in error, got: %v", err)
	}
}

func TestProviderHTTPClientErrorNeverContainsRequestURL(t *testing.T) {
	// Simulate a provider whose per-request URL carries a credential (as
	// Google Cloud Translation's ?key=... does) by pointing at an address
	// nothing is listening on, so http.Client.Do fails with a *url.Error
	// that would normally embed the full URL, key included.
	secretURL := "http://127.0.0.1:1/translate?key=" + secretMarker
	c := &providerHTTPClient{http: &http.Client{Timeout: 500 * time.Millisecond}, retries: 0, retryBase: time.Millisecond, name: "testprovider"}
	var out map[string]any
	err := c.doJSON(context.Background(), newBuild(http.MethodGet, secretURL), &out)
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Fatalf("error leaked the request URL/credential: %v", err)
	}
}

func TestProviderHTTPClientRespectsCancellation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &providerHTTPClient{http: srv.Client(), retries: 2, retryBase: time.Millisecond, name: "testprovider"}
	var out map[string]any
	err := c.doJSON(ctx, newBuild(http.MethodGet, srv.URL), &out)
	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
}

func TestProviderHTTPClientMalformedJSONIsRedacted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json: " + secretMarker))
	}))
	defer srv.Close()

	c := &providerHTTPClient{http: srv.Client(), retries: 0, retryBase: time.Millisecond, name: "testprovider"}
	var out map[string]any
	err := c.doJSON(context.Background(), newBuild(http.MethodGet, srv.URL), &out)
	if err == nil {
		t.Fatal("expected decode error")
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Fatalf("decode error leaked response body: %v", err)
	}
}
