package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"baseprog/internal/platform/apikeys"
)

func TestMeteringMiddleware(t *testing.T) {
	rdb := newTestRedis(t)
	h := MeteringMiddleware(rdb)(okHandler())

	req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
	req.Header.Set("X-API-Key", "somekey")
	h.ServeHTTP(httptest.NewRecorder(), req)
	h.ServeHTTP(httptest.NewRecorder(), req)

	key := "usage:" + apikeys.HashID("somekey") + ":currency/keys:" + time.Now().Format("2006-01-02")
	got, err := rdb.Get(req.Context(), key).Int()
	if err != nil {
		t.Fatalf("redis get %q: %v", key, err)
	}
	if got != 2 {
		t.Fatalf("expected usage counter 2, got %d", got)
	}
}

func TestMeteringMiddlewareNilRedisNoop(t *testing.T) {
	h := MeteringMiddleware(nil)(okHandler())
	req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 even with nil redis, got %d", rec.Code)
	}
}

func TestServiceEndpoint(t *testing.T) {
	cases := map[string]string{
		"/v1/currency/latest": "currency/latest",
		"/v1/currency/symbol": "currency/symbol",
		"/healthz":            "healthz",
	}
	for path, want := range cases {
		if got := serviceEndpoint(path); got != want {
			t.Errorf("serviceEndpoint(%q) = %q, want %q", path, got, want)
		}
	}
}
