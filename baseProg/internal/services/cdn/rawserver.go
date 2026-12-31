package cdn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core/transport/httpapi"
	"baseprog/internal/platform/apikeys"
	"baseprog/internal/platform/traffic"
)

// RawServer is a SECOND HTTP listener, deliberately separate from the
// service's core.Service endpoints (which already reach NATS and the
// main JSON HTTP API for free). Upload and download are raw bytes, not
// JSON: httpapi's transport reads a whole request body as one <1MB JSON
// document (see httpapi.buildRequest) and every response is
// Content-Type: application/json — neither fits a multi-hundred-MB video
// upload or serving one back with Range support for seeking. Rather than
// bending that shared transport to accommodate one service's binary
// payloads, this runs its own minimal http.Server on its own port,
// reusing this platform's existing API-key store for the one endpoint
// that needs auth (upload) via the same httpapi.AuthMiddleware every
// other service's write path already relies on.
type RawServer struct {
	traffic        *traffic.Recorder
	store          *Store
	maxUploadBytes int64
	publicBaseURL  string
	uploadSem      chan struct{}
	httpServer     *http.Server
}

// RawOption configures the raw listener.
type RawOption func(*RawServer)

// WithPublicBaseURL sets the configured public base for upload
// response links; the request Host is never reflected when set.
func WithPublicBaseURL(u string) RawOption {
	return func(s *RawServer) { s.publicBaseURL = strings.TrimRight(u, "/") }
}

// NewRawServer builds the raw upload/serve listener. rdb may be nil
// (Redis unreachable at startup) — auth then falls back to whatever
// static API_KEYS the process was given, same degrade-gracefully-but-
// never-open-access rule httpapi.New documents for its own auth.
func NewRawServer(addr string, store *Store, maxUploadBytes int64, rdb *redis.Client, staticKeys map[string]string, recorders ...*traffic.Recorder) *RawServer {
	return newRawServer(addr, store, maxUploadBytes, rdb, staticKeys, recorders, nil)
}

// NewRawServerWithOptions is NewRawServer with explicit options.
func NewRawServerWithOptions(addr string, store *Store, maxUploadBytes int64, rdb *redis.Client, staticKeys map[string]string, rec *traffic.Recorder, opts ...RawOption) *RawServer {
	var recs []*traffic.Recorder
	if rec != nil {
		recs = []*traffic.Recorder{rec}
	}
	return newRawServer(addr, store, maxUploadBytes, rdb, staticKeys, recs, opts)
}

func newRawServer(addr string, store *Store, maxUploadBytes int64, rdb *redis.Client, staticKeys map[string]string, recorders []*traffic.Recorder, opts []RawOption) *RawServer {
	var rec *traffic.Recorder
	if len(recorders) > 0 {
		rec = recorders[0]
	} else if rdb != nil {
		rec = traffic.NewRecorder(traffic.NewRedisStore(rdb))
	}
	keys := apikeys.NewStore(rdb, staticKeys)

	srv := &RawServer{traffic: rec, store: store, maxUploadBytes: maxUploadBytes, uploadSem: make(chan struct{}, 8)}
	for _, o := range opts {
		o(srv)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	// Upload charges the same shared plan quota counter as the JSON
	// gateway and public NATS (LAW-BASEPROG-QUOTA-01/02): a free key
	// cannot bypass its 30/min cap by switching to this listener.
	mux.Handle("POST /upload", httpapi.AuthMiddlewareScoped(keys, "cdn", "upload")(
		httpapi.RateLimitMiddleware(rdb, httpapi.DefaultPlanLimits)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			srv.handleUpload(w, r)
		}))))
	// Serving is deliberately public — no auth — since an unguessable id
	// is what makes a link usable as a CDN URL at all (a subscriber's
	// browser or Cloudflare's own edge cache can't attach an API key).
	mux.HandleFunc("GET /f/{id}/{filename}", func(w http.ResponseWriter, r *http.Request) {
		handleServe(w, r, store, rec)
	})

	srv.httpServer = &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Minute,
		WriteTimeout:      10 * time.Minute,
		IdleTimeout:       60 * time.Second,
	}
	return srv
}

func (s *RawServer) ListenAndServe() error              { return s.httpServer.ListenAndServe() }
func (s *RawServer) Shutdown(ctx context.Context) error { return s.httpServer.Shutdown(ctx) }

func (s *RawServer) handleUpload(w http.ResponseWriter, r *http.Request) {
	store, maxUploadBytes, rec := s.store, s.maxUploadBytes, s.traffic
	select {
	case s.uploadSem <- struct{}{}:
		defer func() { <-s.uploadSem }()
	default:
		writeJSONError(w, http.StatusTooManyRequests, "too many concurrent uploads")
		return
	}
	owner, keyID := traffic.PlatformOwner, ""
	if id, ok := httpapi.IdentityFromContext(r.Context()); ok && !id.Legacy {
		owner = traffic.CredentialOwner(id.Owner, false)
		if owner != traffic.PlatformOwner {
			keyID = id.KeyID
		}
	}
	// Fail-closed reservation when enforcement is on (TRAFFIC-12):
	// known Content-Length reserves before the body is consumed.
	reserveBytes := r.ContentLength
	if reserveBytes < 0 {
		reserveBytes = maxUploadBytes
	}
	reserveBytes += traffic.ChunkBytes // delivery leg (JSON reply) too
	binding, reservation, err := rec.ReserveBefore(r.Context(), owner, reserveBytes)
	if err != nil {
		writeJSONError(w, http.StatusPaymentRequired, "insufficient traffic balance")
		return
	}
	// Every error path after reserving releases the reservation
	// (TRAFFIC-12); a release failure is logged, never ignored.
	release := func() {
		if rerr := rec.ReleaseReservation(r.Context(), binding, reservation); rerr != nil {
			log.Printf("traffic: release cdn/upload reservation: %v", rerr)
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB held in memory; the rest spills to a temp file — standard multipart behavior
		release()
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid upload (over the %dMB limit, or malformed multipart form)", maxUploadBytes>>20))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		release()
		writeJSONError(w, http.StatusBadRequest, `missing "file" field`)
		return
	}
	defer file.Close()

	// Sniff from the first bytes, then stream the whole file to
	// disk; a large upload never sits whole in memory.
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	if n == 0 {
		release()
		writeJSONError(w, http.StatusBadRequest, "empty file")
		return
	}
	contentType := http.DetectContentType(head)
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		release()
		writeJSONError(w, http.StatusInternalServerError, "read upload")
		return
	}
	meta, err := store.SaveReaderWithOwner(io.LimitReader(file, maxUploadBytes), header.Filename, contentType, "", owner)
	if err != nil {
		release()
		log.Printf("cdn: save: %v", err)
		if err != nil && strings.Contains(err.Error(), "quota") {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "storage quota exceeded")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}
	dataLen := meta.Size

	w.Header().Set("Content-Type", "application/json")
	svc := &Service{publicBaseURL: s.publicBaseURL}
	respMeta := svc.toResponse(meta)
	if s.publicBaseURL == "" {
		respMeta.URL = fileURL(r, meta)
	}
	resp, _ := json.Marshal(respMeta)
	w.Write(resp)
	// File payload is the download leg (multipart framing excluded);
	// the JSON reply is the delivery/upload leg (TRAFFIC-02/06).
	var reportID string
	if rec != nil {
		var reservationIDs []string
		if reservation != "" {
			reservationIDs = []string{reservation}
		}
		rep, rerr := rec.Record(r.Context(), traffic.Operation{
			ReportID: binding.ReportID, OperationID: binding.OperationID,
			ReservationIDs: reservationIDs,
			Owner:          owner, KeyID: keyID, Service: "cdn", Endpoint: "upload",
			Legs: []traffic.LegBytes{
				{Leg: traffic.LegRequest, Bytes: dataLen},
				{Leg: traffic.LegDelivery, Bytes: int64(len(resp))},
			},
		})
		reportID = rep.ReportID
		if rerr != nil {
			log.Printf("traffic: record cdn/upload: %v", rerr)
		}
	}
	// Settle ALL legs (file payload + delivery reply); a settle
	// failure is logged and recorded on the report, never ignored.
	if serr := rec.SettleReservation(r.Context(), binding, reservation, dataLen+int64(len(resp))); serr != nil {
		log.Printf("traffic: settle cdn/upload: %v", serr)
		if rec != nil {
			_ = rec.NoteSettleError(r.Context(), reportID, serr)
		}
	}
}

// fileURL reflects the request's own scheme+host — the raw server has
// no configured PublicBaseURL of its own; callers that want the
// cdn.ir404.site-branded link should read it from the `get`/`list`/
// `fetch-external` JSON endpoints instead, which do know PublicBaseURL.
// This is still a usable, correct link either way (Caddy/Cloudflare
// forward the real Host header through).
func fileURL(r *http.Request, m Meta) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/f/%s/%s", scheme, r.Host, m.ID, url.PathEscape(m.Filename))
}

type serveCountingWriter struct {
	http.ResponseWriter
	n       int64
	ctx     context.Context
	credit  *traffic.Credit
	blocked bool
}

func (c *serveCountingWriter) Write(p []byte) (int, error) {
	// Delivery never exceeds reserved credit (TRAFFIC-12): reserve a
	// fresh chunk before more bytes move, or stop delivery here.
	if err := c.credit.Ensure(c.ctx, int64(len(p))); err != nil {
		c.blocked = true
		return 0, err
	}
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	c.credit.Mark(int64(n))
	return n, err
}

// rangeLen returns the byte count a single Range header will deliver,
// so the reservation matches the known delivery size.
func rangeLen(header string, size int64) (int64, bool) {
	if !strings.HasPrefix(header, "bytes=") || strings.Contains(header, ",") {
		return 0, false
	}
	lo, hi, ok := strings.Cut(strings.TrimPrefix(header, "bytes="), "-")
	if !ok {
		return 0, false
	}
	if lo == "" { // suffix range: last hi bytes
		n, err := strconv.ParseInt(hi, 10, 64)
		if err != nil || n <= 0 {
			return 0, false
		}
		if n > size {
			n = size
		}
		return n, true
	}
	start, err := strconv.ParseInt(lo, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, false
	}
	end := size - 1
	if hi != "" {
		if end, err = strconv.ParseInt(hi, 10, 64); err != nil || end < start {
			return 0, false
		}
		if end >= size {
			end = size - 1
		}
	}
	return end - start + 1, true
}
func (c *serveCountingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func handleServe(w http.ResponseWriter, r *http.Request, store *Store, rec *traffic.Recorder) {
	id := r.PathValue("id")
	path, meta, err := store.Open(id)
	if err == ErrNotFound {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("cdn: open %s: %v", id, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", meta.ContentType)
	// LAW-EDGE-09 safe public serving: never sniff, never execute in
	// this origin, download rather than render active content.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Disposition", contentDisposition(meta.Filename))
	// Immutable: an id is never reused or overwritten (Store.Save always
	// mints a fresh one), so a client — or Cloudflare's own edge cache —
	// can cache this response forever without ever needing to revalidate.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+meta.ID+`"`)
	// File owner was stamped from the uploader credential; a
	// reserved/malformed stored owner is the platform bucket.
	owner := traffic.CredentialOwner(meta.Owner, false)
	// Fail-closed reservation gate (TRAFFIC-12/14): in enforce mode
	// the file owner reserves the known delivery size (Range length
	// or file size) BEFORE any byte is served; insufficient balance
	// or an unavailable reserver rejects with 402 and nothing is
	// delivered. Platform-owned files are never blocked or charged;
	// shadow mode reserves nothing.
	initial := meta.Size
	if n, ok := rangeLen(r.Header.Get("Range"), meta.Size); ok {
		initial = n
	}
	var credit *traffic.Credit
	if rec != nil {
		var err error
		credit, err = rec.NewCredit(r.Context(), owner, initial)
		if err != nil {
			writeJSONError(w, http.StatusPaymentRequired, "insufficient traffic balance")
			return
		}
	}
	// Actual bytes written (Range/partial/abort count what moved) are
	// the delivery leg, attributed to the file owner (TRAFFIC-05/06).
	cw := &serveCountingWriter{ResponseWriter: w, ctx: r.Context(), credit: credit}
	http.ServeFile(cw, r, path)
	var reportID string
	if rec != nil && cw.n > 0 {
		result := "complete"
		if cw.blocked {
			result = "partial"
		}
		rep, rerr := rec.Record(r.Context(), traffic.Operation{
			ReportID: credit.OperationID(), OperationID: credit.OperationID(),
			ReservationIDs: credit.ReservationIDs(),
			Owner:          owner, Service: "cdn", Endpoint: "serve",
			Legs:   []traffic.LegBytes{{Leg: traffic.LegDelivery, Bytes: cw.n}},
			Result: result,
		})
		reportID = rep.ReportID
		if rerr != nil {
			log.Printf("traffic: record cdn/serve: %v", rerr)
		}
	}
	// Settle actual delivered bytes (releases the unused part; an
	// untouched reservation is released). Failure is logged and
	// recorded on the report, never ignored.
	if serr := credit.Settle(r.Context()); serr != nil {
		log.Printf("traffic: settle cdn/serve: %v", serr)
		if rec != nil {
			_ = rec.NoteSettleError(r.Context(), reportID, serr)
		}
	}
}

// contentDisposition escapes the filename for the header: quotes,
// backslashes and controls can never break out of the value, and a
// UTF-8 filename* carries non-ASCII names.
func contentDisposition(filename string) string {
	var b strings.Builder
	for _, r := range filename {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	safe := b.String()
	if safe == "" {
		safe = "file"
	}
	return "attachment; filename=\"" + safe + "\"; filename*=UTF-8''" + url.PathEscape(filename)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
