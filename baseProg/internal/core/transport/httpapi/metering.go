package httpapi

import (
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// countingReader counts payload bytes actually read (partial transfers
// count what moved). Headers/TLS/framing never pass through here.
type countingReader struct {
	r       io.ReadCloser
	n       int64
	ctx     context.Context
	credit  *traffic.Credit // enforce-mode chunk credit; nil/unlimited in shadow
	blocked bool
}

func (c *countingReader) Read(p []byte) (int, error) {
	// Fail-closed chunk credit (TRAFFIC-12): reserve before the
	// request bytes are consumed; insufficient stops the read.
	if err := c.credit.Ensure(c.ctx, int64(len(p))); err != nil {
		c.blocked = true
		return 0, err
	}
	n, err := c.r.Read(p)
	c.n += int64(n)
	c.credit.Mark(int64(n))
	return n, err
}
func (c *countingReader) Close() error { return c.r.Close() }

// countingWriter counts payload bytes actually written to the project.
type countingWriter struct {
	http.ResponseWriter
	n       int64
	status  int
	ctx     context.Context
	credit  *traffic.Credit
	blocked bool
}

func (c *countingWriter) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}
func (c *countingWriter) Write(p []byte) (int, error) {
	// Delivery never exceeds reserved credit: a fresh chunk is
	// reserved before more bytes move, or delivery stops here.
	if err := c.credit.Ensure(c.ctx, int64(len(p))); err != nil {
		c.blocked = true
		return 0, err
	}
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	c.credit.Mark(int64(n))
	return n, err
}
func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// MeteringMiddleware measures real download/upload payload bytes for one
// authorized HTTP request and records a usage report in the durable
// traffic outbox (LAW-BASEPROG-TRAFFIC-01/02/06/11/14), attributed to the
// credential owner from auth context — never to a body claim. The old
// per-key/per-endpoint/per-day request counter is kept alongside (it is a
// request count, not a byte count, and never substitutes for the report).
// The recorder and Redis client are the shared ones injected from
// main (A2-P1-03); in enforce mode a project request without a
// recorder is rejected instead of passing unmeasured.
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
			id, hasID := identityFromContext(r.Context())
			owner, keyID := traffic.PlatformOwner, ""
			if hasID && !id.Legacy {
				// Credential owner only; a reserved/malformed owner
				// claim falls into the platform bucket, never a
				// project (TRAFFIC-04/15).
				owner = traffic.CredentialOwner(id.Owner, false)
				if owner != traffic.PlatformOwner {
					keyID = id.KeyID
				}
			} else if hasID {
				keyID = id.KeyID // legacy key: platform bucket, never charged, never blocked
			}
			// Fail-closed reservation gate (TRAFFIC-12/14): in
			// enforce mode a project request reserves chunk credit
			// BEFORE the handler runs; insufficient balance or an
			// unavailable reserver rejects with 402 and the handler
			// never runs. Shadow mode and platform/legacy traffic
			// pass unlimited and nothing is deducted.
			if rec == nil && owner != traffic.PlatformOwner &&
				os.Getenv("BASEPROG_TRAFFIC_ENFORCE") == "1" {
				writeError(w, http.StatusServiceUnavailable, errors.New("traffic recorder unavailable"))
				return
			}
			var credit *traffic.Credit
			if rec != nil {
				initial := r.ContentLength
				var err error
				credit, err = rec.NewCredit(r.Context(), owner, initial)
				if err != nil {
					writeError(w, http.StatusPaymentRequired, errors.New("insufficient traffic balance"))
					return
				}
			}
			var in *countingReader
			if r.Body != nil {
				in = &countingReader{r: r.Body, ctx: r.Context(), credit: credit}
				r.Body = in
			}
			out := &countingWriter{ResponseWriter: w, status: http.StatusOK, ctx: r.Context(), credit: credit}
			defer func() {
				if v := recover(); v != nil {
					out.status = http.StatusInternalServerError
					recordTraffic(r, rec, rdb, credit, owner, keyID, in, out)
					panic(v)
				}
				recordTraffic(r, rec, rdb, credit, owner, keyID, in, out)
			}()
			next.ServeHTTP(out, r)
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

// recordTraffic persists the usage counter and the traffic report
// with a detached, deadline-bound context so client disconnects and
// handler panics do not lose it (A2-P1-15).
func recordTraffic(r *http.Request, rec *traffic.Recorder, rdb *redis.Client,
	credit *traffic.Credit, owner, keyID string, in *countingReader, out *countingWriter) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if rdb != nil {
		apiKey := r.Header.Get("X-API-Key")
		day := time.Now().Format("2006-01-02")
		meterKey := "usage:" + apikeys.HashID(apiKey) + ":" + serviceEndpoint(r.URL.Path) + ":" + day
		pipe := rdb.TxPipeline()
		pipe.Incr(ctx, meterKey)
		pipe.Expire(ctx, meterKey, 400*24*time.Hour)
		if _, err := pipe.Exec(ctx); err != nil {
			log.Printf("traffic: usage counter: %v", err)
		}
	}
	if rec == nil {
		return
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
	if out.blocked || (in != nil && in.blocked) {
		result = "partial"
	}
	rep, rerr := rec.Record(ctx, traffic.Operation{
		ReportID: credit.OperationID(), OperationID: credit.OperationID(),
		ReservationIDs: credit.ReservationIDs(),
		Owner:          owner, KeyID: keyID, Service: svc, Endpoint: ep,
		Legs: []traffic.LegBytes{
			{Leg: traffic.LegRequest, Bytes: down},
			{Leg: traffic.LegDelivery, Bytes: out.n},
		},
		Result: result,
	})
	if rerr != nil {
		log.Printf("traffic: record %s/%s: %v", svc, ep, rerr)
	}
	if serr := credit.Settle(ctx); serr != nil {
		log.Printf("traffic: settle %s/%s: %v", svc, ep, serr)
		_ = rec.NoteSettleError(ctx, rep.ReportID, serr)
	}
}
