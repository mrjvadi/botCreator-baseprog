package cdn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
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
	httpServer     *http.Server
}

// NewRawServer builds the raw upload/serve listener. rdb may be nil
// (Redis unreachable at startup) — auth then falls back to whatever
// static API_KEYS the process was given, same degrade-gracefully-but-
// never-open-access rule httpapi.New documents for its own auth.
func NewRawServer(addr string, store *Store, maxUploadBytes int64, rdb *redis.Client, staticKeys map[string]string, recorders ...*traffic.Recorder) *RawServer {
	var rec *traffic.Recorder
	if len(recorders) > 0 {
		rec = recorders[0]
	} else if rdb != nil {
		rec = traffic.NewRecorder(traffic.NewRedisStore(rdb))
	}
	keys := apikeys.NewStore(rdb, staticKeys)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("ok")) })
	// Upload charges the same shared plan quota counter as the JSON
	// gateway and public NATS (LAW-BASEPROG-QUOTA-01/02): a free key
	// cannot bypass its 30/min cap by switching to this listener.
	mux.Handle("POST /upload", httpapi.AuthMiddlewareScoped(keys, "cdn", "upload")(
		httpapi.RateLimitMiddleware(rdb, httpapi.DefaultPlanLimits)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handleUpload(w, r, store, maxUploadBytes, rec)
		}))))
	// Serving is deliberately public — no auth — since an unguessable id
	// is what makes a link usable as a CDN URL at all (a subscriber's
	// browser or Cloudflare's own edge cache can't attach an API key).
	mux.HandleFunc("GET /f/{id}/{filename}", func(w http.ResponseWriter, r *http.Request) {
		handleServe(w, r, store, rec)
	})

	return &RawServer{
		traffic:        rec,
		store:          store,
		maxUploadBytes: maxUploadBytes,
		httpServer: &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 10 * time.Second,
		},
	}
}

func (s *RawServer) ListenAndServe() error              { return s.httpServer.ListenAndServe() }
func (s *RawServer) Shutdown(ctx context.Context) error { return s.httpServer.Shutdown(ctx) }

type uploadResponse struct {
	Meta
	URL string `json:"url"`
}

func handleUpload(w http.ResponseWriter, r *http.Request, store *Store, maxUploadBytes int64, rec *traffic.Recorder) {
	owner, keyID := traffic.PlatformOwner, ""
	if id, ok := httpapi.IdentityFromContext(r.Context()); ok && !id.Legacy && id.Owner != "" {
		owner, keyID = id.Owner, id.KeyID
	}
	// Fail-closed reservation when enforcement is on (TRAFFIC-12):
	// known Content-Length reserves before the body is consumed.
	reserveBytes := r.ContentLength
	if reserveBytes < 0 {
		reserveBytes = maxUploadBytes
	}
	reservation, err := rec.ReserveBefore(r.Context(), owner, reserveBytes)
	if err != nil {
		writeJSONError(w, http.StatusPaymentRequired, "insufficient traffic balance")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil { // 32MB held in memory; the rest spills to a temp file — standard multipart behavior
		writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("invalid upload (over the %dMB limit, or malformed multipart form): %v", maxUploadBytes>>20, err))
		return
	}
	defer r.MultipartForm.RemoveAll()

	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, `missing "file" field`)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(file)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "read upload")
		return
	}
	if len(data) == 0 {
		writeJSONError(w, http.StatusBadRequest, "empty file")
		return
	}

	// Sniffed from the actual bytes, not trusted from the client-supplied
	// header — this link gets embedded in <img>/<video> tags, so serving
	// a wrong/spoofable Content-Type back out is a real risk (a browser
	// can MIME-sniff a mislabeled response and execute it as script).
	contentType := http.DetectContentType(data)

	meta, err := store.SaveWithOwner(data, header.Filename, contentType, "", owner)
	if err != nil {
		log.Printf("cdn: save: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	w.Header().Set("Content-Type", "application/json")
	resp, _ := json.Marshal(uploadResponse{Meta: meta, URL: fileURL(r, meta)})
	w.Write(resp)
	// File payload is the download leg (multipart framing excluded);
	// the JSON reply is the delivery/upload leg (TRAFFIC-02/06).
	if rec != nil {
		if _, rerr := rec.Record(r.Context(), traffic.Operation{
			Owner: owner, KeyID: keyID, Service: "cdn", Endpoint: "upload",
			Legs: []traffic.LegBytes{
				{Leg: traffic.LegRequest, Bytes: int64(len(data))},
				{Leg: traffic.LegDelivery, Bytes: int64(len(resp))},
			},
		}); rerr != nil {
			log.Printf("traffic: record cdn/upload: %v", rerr)
		}
	}
	_ = rec.SettleReservation(r.Context(), reservation, int64(len(data)))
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
	n int64
}

func (c *serveCountingWriter) Write(p []byte) (int, error) {
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	return n, err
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
	w.Header().Set("Content-Disposition", "attachment; filename=\""+meta.Filename+"\"")
	// Immutable: an id is never reused or overwritten (Store.Save always
	// mints a fresh one), so a client — or Cloudflare's own edge cache —
	// can cache this response forever without ever needing to revalidate.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("ETag", `"`+meta.ID+`"`)
	// Actual bytes written (Range/partial/abort count what moved) are
	// the delivery leg, attributed to the file owner (TRAFFIC-05/06).
	cw := &serveCountingWriter{ResponseWriter: w}
	http.ServeFile(cw, r, path)
	if rec != nil && cw.n > 0 {
		owner := meta.Owner
		if owner == "" {
			owner = traffic.PlatformOwner
		}
		if _, rerr := rec.Record(r.Context(), traffic.Operation{
			Owner: owner, Service: "cdn", Endpoint: "serve",
			Legs:   []traffic.LegBytes{{Leg: traffic.LegDelivery, Bytes: cw.n}},
			Result: "complete",
		}); rerr != nil {
			log.Printf("traffic: record cdn/serve: %v", rerr)
		}
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
