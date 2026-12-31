package httpapi

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
)

var errRateLimited = errors.New("rate limit exceeded")

// PlanLimits is requests-per-minute per plan name.
type PlanLimits map[string]int

// DefaultPlanLimits is the one plan catalogue (free 30, pro 600),
// shared by the JSON gateway and the cdn raw upload listener so both
// charge the same budget the public NATS transport charges
// (LAW-BASEPROG-QUOTA-01/02).
var DefaultPlanLimits = PlanLimits(apikeys.PlanLimits())

// RateLimitMiddleware enforces a per-key, fixed-window (1 minute) request
// budget in the shared apikeys counter — the same counter public NATS
// and cdn upload charge, so switching transport cannot bypass the cap.
// A plan with no configured limit is rejected (403): unknown plans never
// get unlimited quota (LAW-BASEPROG-QUOTA-02). A nil Redis client or
// a Redis error fails closed with 503 (A2-P1-03).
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
				writeError(w, http.StatusServiceUnavailable, errors.New("quota check unavailable"))
				return
			}
			keyID := apikeys.HashID(r.Header.Get("X-API-Key"))
			if id, ok := identityFromContext(r.Context()); ok && id.KeyID != "" {
				keyID = id.KeyID
			}
			err := apikeys.ConsumeQuotaWithLimit(r.Context(), rdb, keyID, limit, time.Now())
			if errors.Is(err, apikeys.ErrQuotaExceeded) {
				w.Header().Set("Retry-After", retryAfterSeconds())
				writeError(w, http.StatusTooManyRequests, errRateLimited)
				return
			}
			if err != nil {
				w.Header().Set("Retry-After", "5")
				writeError(w, http.StatusServiceUnavailable, errors.New("quota check unavailable"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// retryAfterSeconds is the real seconds until the fixed window
// rolls over (A2-P2-03), not a constant.
func retryAfterSeconds() string {
	remain := 60 - time.Now().Unix()%60
	if remain < 1 {
		remain = 1
	}
	return strconv.FormatInt(remain, 10)
}
