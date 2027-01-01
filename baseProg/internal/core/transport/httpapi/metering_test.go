package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

func TestMeteringMiddleware(t *testing.T) {
	rdb := newTestRedis(t)
	h := MeteringMiddlewareWith(nil, rdb)(okHandler())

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
	h := MeteringMiddlewareWith(nil, nil)(okHandler())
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

// Real payload bytes, download and upload separate, owner from credential.
func TestMeteringMeasuresPayloadBytes(t *testing.T) {
	store := traffic.NewMemoryStore()
	rec := traffic.NewRecorder(store)
	h := MeteringMiddlewareWith(rec, nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := make([]byte, 64)
		n, _ := r.Body.Read(body)
		_ = n
		w.Write([]byte(strings.Repeat("z", 321)))
	}))
	req := httptest.NewRequest(http.MethodPost, "/v1/news/latest", strings.NewReader(strings.Repeat("q", 64)))
	ctx := context.WithValue(req.Context(), ctxKeyIdentity{}, apikeys.Identity{
		KeyID: "hash1", Owner: "proj-a", Plan: "pro", Quota: 600,
	})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req.WithContext(ctx))
	reports, err := rec.Usage(context.Background(), "proj-a", 10)
	if err != nil || len(reports) != 1 {
		t.Fatalf("reports=%v err=%v", reports, err)
	}
	if reports[0].DownloadBytes != 64 || reports[0].UploadBytes != 321 {
		t.Fatalf("bytes down/up = %d/%d, want 64/321", reports[0].DownloadBytes, reports[0].UploadBytes)
	}
	if reports[0].Service != "news" || reports[0].Endpoint != "latest" {
		t.Fatalf("service/endpoint: %+v", reports[0])
	}
}
