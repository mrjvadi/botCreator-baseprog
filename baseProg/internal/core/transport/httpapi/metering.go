package httpapi

import (
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// countingReader counts payload bytes actually read (partial transfers
// count what moved). Headers/TLS/framing never pass through here.
type countingReader struct {
	r io.ReadCloser
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
func (c *countingReader) Close() error { return c.r.Close() }

// countingWriter counts payload bytes actually written to the project.
type countingWriter struct {
	http.ResponseWriter
	n      int64
	status int
}

func (c *countingWriter) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}
func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	return n, err
}
func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// MeteringMiddleware measures real download/upload payload bytes for one
// authorized HTTP request and records a usage report in the durable
// traffic outbox (LAW-BASEPROG-TRAFFIC-01/02/06/11/14), attributed to the
// credential owner from auth context — never to a body claim. The old
// per-key/per-endpoint/per-day request counter is kept alongside (it is a
// request count, not a byte count, and never substitutes for the report).
// With nil Redis there is no durable outbox, so metering no-ops rather
// than reporting into the void; auth/ratelimit behaviour is unchanged.
func MeteringMiddleware(rdb *redis.Client) func(http.Handler) http.Handler {
	if rdb == nil {
		return MeteringMiddlewareWith(nil, nil)
	}
	rec := traffic.NewRecorder(traffic.NewRedisStore(rdb))
	return MeteringMiddlewareWith(rec, rdb)
}

// MeteringMiddlewareWith is MeteringMiddleware with an explicit recorder
// (wired with a sender in cmd/server; faked in tests).
func MeteringMiddlewareWith(rec *traffic.Recorder, rdb *redis.Client) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var in *countingReader
			if r.Body != nil {
				in = &countingReader{r: r.Body}
				r.Body = in
			}
			out := &countingWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(out, r)

			id, hasID := identityFromContext(r.Context())
			if rdb != nil {
				apiKey := r.Header.Get("X-API-Key")
				day := time.Now().Format("2006-01-02")
				meterKey := "usage:" + apikeys.HashID(apiKey) + ":" + serviceEndpoint(r.URL.Path) + ":" + day
				rdb.Incr(r.Context(), meterKey)
			}
			if rec == nil {
				return
			}
			owner, keyID := traffic.PlatformOwner, ""
			if hasID && !id.Legacy && id.Owner != "" {
				owner, keyID = id.Owner, id.KeyID
			} else if hasID {
				keyID = id.KeyID // legacy key: platform bucket, never charged
			}
			svc, ep := splitServiceEndpoint(r.URL.Path)
			var down int64
			if in != nil {
				down = in.n
			}
			result := "complete"
			if out.status >= 400 {
				result = "rejected"
			}
			if _, err := rec.Record(r.Context(), traffic.Operation{
				Owner: owner, KeyID: keyID, Service: svc, Endpoint: ep,
				Legs: []traffic.LegBytes{
					{Leg: traffic.LegRequest, Bytes: down},
					{Leg: traffic.LegDelivery, Bytes: out.n},
				},
				Result: result,
			}); err != nil {
				log.Printf("traffic: record %s/%s: %v", svc, ep, err)
			}
		})
	}
}

func splitServiceEndpoint(path string) (string, string) {
	se := serviceEndpoint(path)
	svc, ep, ok := strings.Cut(se, "/")
	if !ok {
		return se, ""
	}
	return svc, ep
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
