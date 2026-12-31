package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
)

// MeteringMiddleware increments a per-key, per-endpoint, per-day usage
// counter in Redis after each authorized request — for a future billing
// job to read. It never blocks or fails the response: a dropped counter
// increment is a billing-accuracy concern, not a request-correctness one.
func MeteringMiddleware(rdb *redis.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r)
			if rdb == nil {
				return
			}
			apiKey := r.Header.Get("X-API-Key")
			day := time.Now().Format("2006-01-02")
			meterKey := "usage:" + apikeys.HashID(apiKey) + ":" + serviceEndpoint(r.URL.Path) + ":" + day
			rdb.Incr(r.Context(), meterKey)
		})
	}
}

// serviceEndpoint turns "/v1/currency/latest" into "currency/latest" —
// the version segment doesn't matter for usage accounting, service+endpoint
// does. Paths with fewer than the expected segments fall back to the path
// as-is minus its leading slash, rather than panicking on a short slice.
func serviceEndpoint(path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) < 3 {
		return strings.TrimPrefix(path, "/")
	}
	return parts[1] + "/" + parts[2]
}
