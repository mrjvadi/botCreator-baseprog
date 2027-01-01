package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// HandlerTimeout bounds one endpoint handler on both transports
// (A2-P1-15). A handler that ignores its context still cannot hold
// the request past the server write timeout.
const HandlerTimeout = 30 * time.Second

// Deps are the shared dependencies injected from main: ONE Redis
// client, ONE key store and ONE traffic recorder for every transport
// (A2-P1-03). httpapi never builds a second Redis client or a shadow
// recorder of its own.
type Deps struct {
	Keys     *apikeys.Store
	Redis    *redis.Client
	Recorder *traffic.Recorder
	// Redirect, when set, serves the public short-link route
	// GET /r/<code> (LAW-BASEPROG-API-08). It is the one public
	// unauthenticated route besides health: it only 302s to the
	// registered https target and counts an aggregate click.
	Redirect http.Handler
}

// New builds the HTTP gateway from injected shared dependencies.
// Every endpoint (except /healthz liveness and /readyz readiness)
// requires an X-API-Key with scope, shared plan quota and traffic
// metering. Readiness requires the shared Redis to answer: a process
// that started while Redis was down reports not-ready and recovers
// without restart when Redis returns (the client reconnects), while
// quota and key resolution fail closed in the meantime (QUOTA-02).
func New(addr string, reg *core.Registry, deps Deps) *http.Server {
	keys := deps.Keys
	if keys == nil {
		keys = apikeys.NewStore(nil, nil) // fail-closed: every key 401
	}
	rdb := deps.Redis
	rec := deps.Recorder

	mux := http.NewServeMux()
	if deps.Redirect != nil {
		mux.Handle("GET /r/{code}", deps.Redirect)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("ok"))
	})
	// /readyz checks exactly one dependency: the shared Redis
	// (round 2). It does not verify Mongo or NATS and must not be
	// read as whole-platform health; deploy health uses each
	// service's own healthcheck. The checked set is named in the
	// response so the limit is explicit, never implied.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ready := rdb != nil
		if ready {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			ready = rdb.Ping(ctx).Err() == nil
		}
		w.Header().Set("Content-Type", "application/json")
		if !ready {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"ready":       ready,
			"checks":      map[string]bool{"redis": ready},
			"not_checked": []string{"mongo", "nats"},
		})
	})
	// Own-usage read contract (LAW-BASEPROG-TRAFFIC-08/09/14): any valid
	// key reads ONLY its credential owner's reports. A project/owner
	// filter in query or body is ignored — it can never widen the result.
	mux.Handle("GET /v1/traffic/usage", AuthMiddleware(keys)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := identityFromContext(r.Context())
		if !ok || id.Legacy || traffic.CredentialOwner(id.Owner, false) == traffic.PlatformOwner {
			writeError(w, http.StatusForbidden, errors.New("usage reports require a project key"))
			return
		}
		if rec == nil {
			writeError(w, http.StatusServiceUnavailable, errors.New("usage store unavailable"))
			return
		}
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("offset"))
		var from, to time.Time
		if v := q.Get("from"); v != "" {
			parsed, err := time.Parse(time.RFC3339, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, errors.New("from must be RFC3339"))
				return
			}
			from = parsed
		}
		if v := q.Get("to"); v != "" {
			parsed, err := time.Parse(time.RFC3339, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, errors.New("to must be RFC3339"))
				return
			}
			to = parsed
		}
		reports, hasMore, err := rec.UsagePage(r.Context(), id.Owner, offset, limit, from, to)
		if err != nil {
			writeError(w, http.StatusInternalServerError, errors.New("usage read failed"))
			return
		}
		var down, up int64
		for _, rep := range reports {
			down += rep.DownloadBytes
			up += rep.UploadBytes
		}
		if reports == nil {
			reports = []traffic.Report{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"owner": id.Owner,
			// Page totals only, never labelled grand totals (A2-P2-12).
			"page_download_bytes": down, "page_upload_bytes": up,
			"limit": limit, "offset": offset, "has_more": hasMore,
			"reports": reports,
		})
	})))
	for _, svc := range reg.Services() {
		for _, ep := range svc.Endpoints() {
			if ep.Internal {
				continue // NATS-only; no HTTP route at all (CORE-02)
			}
			pattern := "/" + svc.Version() + "/" + svc.Name() + "/" + ep.Name
			var h http.Handler = handle(ep.Handler)
			h = MeteringMiddlewareWith(rec, rdb)(h)
			h = RateLimitMiddleware(rdb, DefaultPlanLimits)(h)
			h = AuthMiddlewareScoped(keys, svc.Name(), ep.Name)(h)
			mux.Handle(pattern, h)
			log.Printf("http: %s", pattern)
		}
	}
	return &http.Server{
		Addr:              addr,
		Handler:           recoverMiddleware(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       35 * time.Second,
		WriteTimeout:      40 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}

// recoverMiddleware turns a handler panic into a generic 500; the
// panic value stays in server logs, never in the response (A2-P1-14).
func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				log.Printf("http: panic %s %s: %v", r.Method, r.URL.Path, v)
				writeError(w, http.StatusInternalServerError, errors.New("internal error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func handle(h core.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodPost {
			w.Header().Set("Allow", "GET, POST")
			writeError(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		req, err := buildRequest(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, errors.New("invalid request body"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), HandlerTimeout)
		defer cancel()
		res, err := h(ctx, req)
		if err != nil {
			status := http.StatusInternalServerError
			msg := "internal error"
			switch {
			case errors.Is(err, core.ErrNotFound):
				status, msg = http.StatusNotFound, "not found"
			case errors.Is(err, core.ErrBadRequest):
				status, msg = http.StatusBadRequest, "bad request"
			default:
				var coded *core.CodedError
				if errors.As(err, &coded) && coded.Status >= 400 && coded.Status < 600 && coded.Code != "" {
					status, msg = coded.Status, coded.Code
				}
			}
			// Raw internal error text never reaches the customer
			// (CORE-03, A2-P1-04); it is logged under the same
			// correlation id the response carries.
			id := correlationID()
			log.Printf("http: %s %s error %s: %v", r.Method, r.URL.Path, id, err)
			writeErrorID(w, status, msg, id)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write(res)
	}
}

// buildRequest uses the body when present; otherwise it folds query
// parameters into a flat JSON object. Body and query together, or a
// multi-valued query key, are rejected instead of silently dropping
// one side (A2-P2-02).
func buildRequest(r *http.Request) ([]byte, error) {
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	q := r.URL.Query()
	if len(body) > 0 {
		if len(q) > 0 {
			return nil, errors.New("body and query must not both be present")
		}
		return body, nil
	}
	if len(q) == 0 {
		return nil, nil
	}
	m := make(map[string]string, len(q))
	for k, v := range q {
		if len(v) != 1 {
			return nil, errors.New("multi-valued query parameter")
		}
		m[k] = v[0]
	}
	return json.Marshal(m)
}

func correlationID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b)
}

// writeError writes a generic error message. Callers pass only
// customer-safe messages; raw internal errors go through handle's
// correlation-id path instead.
func writeError(w http.ResponseWriter, status int, err error) {
	writeErrorID(w, status, err.Error(), correlationID())
}

func writeErrorID(w http.ResponseWriter, status int, msg, id string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Correlation-Id", id)
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg, "correlation_id": id})
}
