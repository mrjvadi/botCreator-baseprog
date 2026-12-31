package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedis(t *testing.T) *redis.Client {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	return rdb
}

func withPlan(plan string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), ctxKeyPlan{}, plan)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	rdb := newTestRedis(t)
	limits := PlanLimits{"free": 3}
	h := withPlan("free")(RateLimitMiddleware(rdb, limits)(okHandler()))

	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
		req.Header.Set("X-API-Key", "somekey")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected 200, got %d", i, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
	req.Header.Set("X-API-Key", "somekey")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("request 4: expected 429, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected a Retry-After header on 429")
	}
}

// A2-P1-03: no Redis client means quota cannot be checked, so the
// request fails closed instead of passing unlimited.
func TestRateLimitMiddlewareNilRedisFailsClosed(t *testing.T) {
	h := withPlan("free")(RateLimitMiddleware(nil, PlanLimits{"free": 1})(okHandler()))
	req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 (fail-closed with nil redis), got %d", rec.Code)
	}
}

func TestRateLimitMiddlewareUnknownPlanRejected(t *testing.T) {
	rdb := newTestRedis(t)
	h := withPlan("enterprise")(RateLimitMiddleware(rdb, PlanLimits{"free": 1})(okHandler()))
	req := httptest.NewRequest(http.MethodGet, "/v1/currency/keys", nil)
	req.Header.Set("X-API-Key", "somekey")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unknown plan: got %d, want 403 (no unlimited quota)", rec.Code)
	}
}
