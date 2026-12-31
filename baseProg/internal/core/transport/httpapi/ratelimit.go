package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
)

var errRateLimited = errors.New("rate limit exceeded")

// PlanLimits is requests-per-minute per plan name.
type PlanLimits map[string]int

// RateLimitMiddleware enforces a per-key, fixed-window (1 minute) request
// budget in Redis. A plan with no configured limit is rejected (403):
// unknown plans never get unlimited quota (LAW-BASEPROG-QUOTA-02). If rdb
// is nil (Redis was unreachable at startup) it fails open — a rate-limiter
// outage degrades to "unlimited," not "block everything," since auth
// (which does matter for security) already ran before this middleware.
func RateLimitMiddleware(rdb *redis.Client, limits PlanLimits) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			plan, _ := planFromContext(r.Context())
			limit, ok := limits[plan]
			if !ok {
				writeError(w, http.StatusForbidden, errors.New("unknown plan"))
				return
			}
			if rdb == nil {
				next.ServeHTTP(w, r)
				return
			}
			ctx := r.Context()
			apiKey := r.Header.Get("X-API-Key")
			windowKey := fmt.Sprintf("ratelimit:%s:%d", apikeys.HashID(apiKey), time.Now().Unix()/60)

			count, err := rdb.Incr(ctx, windowKey).Result()
			if err != nil {
				// LAW-TENANT-01: quota fails closed, never silently
				// unlimited, when Redis errors mid-request.
				w.Header().Set("Retry-After", "60")
				writeError(w, http.StatusServiceUnavailable, errors.New("quota check unavailable"))
				return
			}
			if count == 1 {
				rdb.Expire(ctx, windowKey, 60*time.Second)
			}
			if int(count) > limit {
				w.Header().Set("Retry-After", "60")
				writeError(w, http.StatusTooManyRequests, errRateLimited)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
