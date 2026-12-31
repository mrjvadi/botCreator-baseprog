package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/env"
)

// defaultPlanLimits is requests-per-minute per plan name. No env var for
// this yet — add one if a plan needs it configurable; today it's small
// enough to hardcode.
var defaultPlanLimits = PlanLimits{"free": 30, "pro": 600}

// New builds an http.Server exposing every registered endpoint as
// /{version}/{service}/{endpoint}. Query parameters are folded into the
// JSON request body so handlers stay transport-agnostic.
//
// Every endpoint (except /healthz) requires an X-API-Key: auth, rate
// limiting, and usage metering are all self-configured here from
// REDIS_URL/API_KEYS — the same config-ownership convention every
// service in this repo follows (see internal/services/currency). Keys
// are Redis-backed and mutable at runtime (create/revoke — see
// internal/platform/apikeys and cmd/server's admin.keys.* subscriptions),
// with API_KEYS as a fallback so a key that was only ever set via env
// keeps working unchanged; auth itself still runs even if Redis is
// unreachable (falls back to that same static map — access control must
// never degrade to "let everyone in" just because Redis is down). Rate
// limiting and metering degrade to no-ops instead, since those aren't a
// security boundary.
func New(addr string, reg *core.Registry) *http.Server {
	rdb := newRedisClient()
	keys := apikeys.NewStore(rdb, loadStaticKeyStore())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	for _, svc := range reg.Services() {
		for _, ep := range svc.Endpoints() {
			if ep.Internal {
				// NATS-only by design — see core.Endpoint.Internal. An
				// API-key holder must not be able to reach these at all.
				continue
			}
			pattern := "/" + svc.Version() + "/" + svc.Name() + "/" + ep.Name
			var h http.Handler = handle(ep.Handler)
			h = MeteringMiddleware(rdb)(h)
			h = RateLimitMiddleware(rdb, defaultPlanLimits)(h)
			h = AuthMiddlewareScoped(keys, svc.Name(), ep.Name)(h)
			mux.Handle(pattern, h)
			log.Printf("http: %s", pattern)
		}
	}
	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

// newRedisClient reads REDIS_URL and pings it once at startup. A failure
// here is logged, not fatal — rate limiting/metering just no-op without it
// (see New's doc comment); nil is a valid, expected return value.
func newRedisClient() *redis.Client {
	url := env.String("REDIS_URL", "redis://127.0.0.1:6379/0")
	opts, err := redis.ParseURL(url)
	if err != nil {
		log.Printf("httpapi: invalid REDIS_URL %q: %v — rate limiting/metering disabled", url, err)
		return nil
	}
	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("httpapi: redis unavailable (%v) — rate limiting/metering disabled, auth still enforced", err)
		return nil
	}
	return rdb
}

func handle(h core.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req, err := buildRequest(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		res, err := h(r.Context(), req)
		if err != nil {
			status := http.StatusInternalServerError
			switch {
			case errors.Is(err, core.ErrNotFound):
				status = http.StatusNotFound
			case errors.Is(err, core.ErrBadRequest):
				status = http.StatusBadRequest
			}
			writeError(w, status, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(res)
	}
}

// buildRequest uses the body when present; otherwise it folds query
// parameters into a flat JSON object ({"key":"value"}), so GET requests
// work naturally: /v1/currency/item?key=price_dollar_rl
func buildRequest(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		return body, nil
	}
	q := r.URL.Query()
	if len(q) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(q))
	for k, v := range q {
		m[k] = v[0]
	}
	return json.Marshal(m)
}

func writeError(w http.ResponseWriter, status int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}
