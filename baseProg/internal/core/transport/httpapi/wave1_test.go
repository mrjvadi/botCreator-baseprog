package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

func wave1Server(t *testing.T, handler core.HandlerFunc) (*http.Server, string) {
	t.Helper()
	rdb := newTestRedis(t)
	store := apikeys.NewStore(rdb, nil)
	_, key, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Owner: "proj-a", Plan: "pro", Scopes: []string{"stub"}})
	if err != nil {
		t.Fatal(err)
	}
	reg := core.NewRegistry()
	reg.Register(stubService{endpoints: []core.Endpoint{{Name: "thing", Handler: handler}}})
	rec := traffic.NewRecorder(traffic.NewMemoryStore())
	return New(":0", reg, Deps{Keys: store, Redis: rdb, Recorder: rec}), key
}

// A2-P1-04: raw internal error text never reaches the customer.
func TestRawHandlerErrorNotLeaked(t *testing.T) {
	srv, key := wave1Server(t, func(ctx context.Context, req []byte) ([]byte, error) {
		return nil, errors.New("dial redis://:secret-password@internal:6379 failed")
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/stub/thing", nil)
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret-password") ||
		strings.Contains(rec.Body.String(), "redis://") {
		t.Fatalf("raw error leaked: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "correlation_id") {
		t.Fatalf("no correlation id: %s", rec.Body.String())
	}
}

// A2-P1-14/A2-P1-15: panic becomes a generic 500 and readiness is
// separate from liveness.
func TestPanicRecoveredAndReadiness(t *testing.T) {
	srv, key := wave1Server(t, func(ctx context.Context, req []byte) ([]byte, error) {
		panic("boom-secret")
	})
	req := httptest.NewRequest(http.MethodGet, "/v1/stub/thing", nil)
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("panic not recovered generically: %d %s", rec.Code, rec.Body.String())
	}
	for path, want := range map[string]int{"/healthz": 200, "/readyz": 200} {
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != want {
			t.Fatalf("%s=%d want %d", path, rec.Code, want)
		}
	}
	// No Redis client: not ready, liveness still ok.
	bare := New(":0", core.NewRegistry(), Deps{})
	rec = httptest.NewRecorder()
	bare.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz without redis=%d, want 503", rec.Code)
	}
}

// A2-P2-02: wrong method 405; body+query together 400.
func TestMethodAndBodyQueryConflict(t *testing.T) {
	srv, key := wave1Server(t, stubEndpointHandler)
	req := httptest.NewRequest(http.MethodDelete, "/v1/stub/thing", nil)
	req.Header.Set("X-API-Key", key)
	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE=%d, want 405", rec.Code)
	}
	req = httptest.NewRequest(http.MethodPost, "/v1/stub/thing?x=1", strings.NewReader(`{}`))
	req.Header.Set("X-API-Key", key)
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("body+query=%d, want 400", rec.Code)
	}
}

// A2-P1-02: repeated 401s trip the brake into 429.
func TestAuthBrakeOverHTTP(t *testing.T) {
	srv, _ := wave1Server(t, stubEndpointHandler)
	var last int
	for i := 0; i < apikeys.MaxAuthFailures+2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v1/stub/thing", nil)
		req.Header.Set("X-API-Key", "wrong-key")
		req.RemoteAddr = "9.9.9.9:1234"
		rec := httptest.NewRecorder()
		srv.Handler.ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after repeated 401 last=%d, want 429", last)
	}
}

// A2-P1-15 round 2 (negative gate): client disconnect mid-response
// (request context cancelled inside the handler) does not lose the
// traffic record; recording uses a detached deadline context.
func TestClientDisconnectStillRecordsTraffic(t *testing.T) {
	rdb := newTestRedis(t)
	store := apikeys.NewStore(rdb, nil)
	_, key, err := store.CreateV2(context.Background(), apikeys.CreateInput{
		Owner: "proj-a", Plan: "pro", Scopes: []string{"stub"}})
	if err != nil {
		t.Fatal(err)
	}
	var cancel context.CancelFunc
	reg := core.NewRegistry()
	reg.Register(stubService{endpoints: []core.Endpoint{{Name: "thing",
		Handler: func(ctx context.Context, req []byte) ([]byte, error) {
			cancel() // client disconnects mid-response
			return []byte(`{"ok":true}`), nil
		}}}})
	rec := traffic.NewRecorder(traffic.NewMemoryStore())
	srv := New(":0", reg, Deps{Keys: store, Redis: rdb, Recorder: rec})
	req := httptest.NewRequest(http.MethodGet, "/v1/stub/thing", nil)
	req.Header.Set("X-API-Key", key)
	ctx, c := context.WithCancel(req.Context())
	cancel = c
	req = req.WithContext(ctx)
	srv.Handler.ServeHTTP(httptest.NewRecorder(), req)
	reports, err := rec.Usage(context.Background(), "proj-a", 10)
	if err != nil || len(reports) != 1 {
		t.Fatalf("disconnect lost traffic record: reports=%v err=%v", reports, err)
	}
}

// Round 2: /readyz names exactly what it checks (Redis) and what
// it does not (Mongo, NATS); it never implies whole-platform
// health it did not verify.
func TestReadyzNamesItsChecks(t *testing.T) {
	bare := New(":0", core.NewRegistry(), Deps{})
	rec := httptest.NewRecorder()
	bare.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz without redis=%d, want 503", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`"redis":false`, `"mongo"`, `"nats"`, "not_checked"} {
		if !strings.Contains(body, want) {
			t.Fatalf("readyz body missing %s: %s", want, body)
		}
	}
}
