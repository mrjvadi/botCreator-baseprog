package cdn

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"time"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/safehttp"
	"baseprog/internal/platform/traffic"
)

// Config combines typed settings with runtime handles. Store is the
// one shared store injected by main (JSON endpoints, raw listener
// and chart all see the same instance); nil builds one from DataDir
// for tests.
type Config struct {
	platformconfig.CDNConfig
	Traffic *traffic.Recorder
	Store   *Store
}

type Service struct {
	traffic       *traffic.Recorder
	store         *Store
	fetcher       *safehttp.Client
	publicBaseURL string
	maxFetchBytes int64

	fetchMu    sync.Mutex
	fetchLocks map[string]*fetchLockEntry
}

// fetchLockEntry is one in-flight pull-through key. Entries are
// reference-counted and removed when the last user releases, so
// the map is bounded by concurrent fetches, never by history.
type fetchLockEntry struct {
	mu   sync.Mutex
	refs int
}

// maxFetchLocks caps concurrent distinct pull-through keys; beyond
// it a fetch is rejected explicitly instead of growing the map.
const maxFetchLocks = 1024

// pullThroughTTL bounds how long a cached external copy is served
// before a fresh fetch, until the owner decides retention policy.
const pullThroughTTL = 24 * time.Hour

func New(cfg Config) *Service {
	store := cfg.Store
	if store == nil {
		var err error
		store, err = NewStore(cfg.DataDir)
		if err != nil {
			panic(fmt.Sprintf("cdn: %v", err))
		}
	}
	if cfg.OwnerQuotaMB > 0 {
		store.SetQuota(int64(cfg.OwnerQuotaMB) << 20)
	}
	return &Service{
		traffic:       cfg.Traffic,
		store:         store,
		fetcher:       safehttp.NewClient(safehttp.Config{Timeout: cfg.FetchTimeout, UserAgent: "BaseProgCDN/1.0"}),
		publicBaseURL: strings.TrimRight(cfg.PublicBaseURL, "/"),
		maxFetchBytes: int64(cfg.MaxUploadMB) << 20,
		fetchLocks:    map[string]*fetchLockEntry{},
	}
}

// Store exposes the shared store for main's raw listener wiring.
func (s *Service) Store() *Store { return s.store }

func (s *Service) Name() string         { return "cdn" }
func (s *Service) Version() string      { return "v1" }
func (s *Service) Agents() []core.Agent { return nil }

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "list", Handler: s.list},
		{Name: "get", Handler: s.get},
		{Name: "delete", Handler: s.delete},
		{Name: "fetch-external", Handler: s.fetchExternal},
	}
}

func (s *Service) url(m Meta) string {
	return fmt.Sprintf("%s/f/%s/%s", s.publicBaseURL, m.ID, url.PathEscape(m.Filename))
}

// metaResponse is the customer view: never the owner, never the raw
// source URL (it can carry a signed query).
type metaResponse struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SourceURL   string    `json:"source_url,omitempty"`
	UploadedAt  time.Time `json:"uploaded_at"`
	URL         string    `json:"url"`
}

func maskSourceURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	u.RawQuery = ""
	u.Fragment = ""
	u.User = nil
	return u.String()
}

func (s *Service) toResponse(m Meta) metaResponse {
	return metaResponse{
		ID: m.ID, Filename: m.Filename, ContentType: m.ContentType,
		Size: m.Size, SourceURL: maskSourceURL(m.SourceURL),
		UploadedAt: m.UploadedAt, URL: s.url(m),
	}
}

func callerOwner(ctx context.Context) string {
	owner, _ := traffic.OwnerFromContext(ctx)
	return owner
}

// list returns only the caller's own files, paginated.
// Request: {"limit":100,"offset":0} (limit capped at 500).
func (s *Service) list(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		Limit  int `json:"limit"`
		Offset int `json:"offset"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.Limit <= 0 {
		body.Limit = 100
	}
	if body.Limit > 500 {
		body.Limit = 500
	}
	if body.Offset < 0 {
		body.Offset = 0
	}
	files, err := s.store.ListForOwner(callerOwner(ctx))
	if err != nil {
		return nil, err
	}
	total := len(files)
	if body.Offset > total {
		body.Offset = total
	}
	end := body.Offset + body.Limit
	if end > total {
		end = total
	}
	out := make([]metaResponse, 0, end-body.Offset)
	for _, m := range files[body.Offset:end] {
		out = append(out, s.toResponse(m))
	}
	return json.Marshal(map[string]any{"count": total, "files": out, "limit": body.Limit, "offset": body.Offset})
}

func (s *Service) get(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.ID == "" {
		return nil, fmt.Errorf("%w: missing \"id\"", core.ErrBadRequest)
	}
	meta, err := s.store.GetMetaForOwner(body.ID, callerOwner(ctx))
	if err == ErrNotFound {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(s.toResponse(meta))
}

// delete removes only the caller's own file; another owner's id is
// not-found and survives. Idempotent for missing ids. Deletion is
// origin-only: immutable edge/browser caches are not recalled.
func (s *Service) delete(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		ID string `json:"id"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.ID == "" {
		return nil, fmt.Errorf("%w: missing \"id\"", core.ErrBadRequest)
	}
	deleted, err := s.store.DeleteForOwner(body.ID, callerOwner(ctx))
	if err == ErrNotFound {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	if err != nil {
		return nil, err
	}
	_ = deleted
	return json.Marshal(map[string]any{"deleted": true, "id": body.ID})
}

// acquireFetchLock locks key's entry and returns its release.
// ok=false means the concurrent-key cap is reached: an explicit
// rejection, never an unbounded map.
func (s *Service) acquireFetchLock(key string) (release func(), ok bool) {
	s.fetchMu.Lock()
	if s.fetchLocks == nil {
		s.fetchLocks = map[string]*fetchLockEntry{}
	}
	entry, exists := s.fetchLocks[key]
	if !exists {
		if len(s.fetchLocks) >= maxFetchLocks {
			s.fetchMu.Unlock()
			return nil, false
		}
		entry = &fetchLockEntry{}
		s.fetchLocks[key] = entry
	}
	entry.refs++
	s.fetchMu.Unlock()

	entry.mu.Lock()
	return func() {
		entry.mu.Unlock()
		s.fetchMu.Lock()
		entry.refs--
		if entry.refs == 0 {
			delete(s.fetchLocks, key)
		}
		s.fetchMu.Unlock()
	}, true
}

// fetchExternal is the owner-scoped pull-through cache: the same
// normalized URL for the same owner is downloaded once (within the
// TTL); another owner's copy is never handed out.
func (s *Service) fetchExternal(ctx context.Context, req []byte) ([]byte, error) {
	var body struct {
		URL string `json:"url"`
	}
	if len(req) > 0 {
		if err := json.Unmarshal(req, &body); err != nil {
			return nil, fmt.Errorf("%w: invalid json", core.ErrBadRequest)
		}
	}
	if body.URL == "" {
		return nil, fmt.Errorf("%w: missing \"url\"", core.ErrBadRequest)
	}
	owner, keyID := traffic.OwnerFromContext(ctx)

	releaseLock, ok := s.acquireFetchLock(owner + "\x00" + NormalizeSourceURL(body.URL))
	if !ok {
		return nil, fmt.Errorf("%w: fetch capacity reached", core.ErrBadRequest)
	}
	defer releaseLock()

	if existing, ok, err := s.store.FindBySourceURLForOwner(body.URL, owner); err != nil {
		return nil, err
	} else if ok && time.Since(existing.UploadedAt) < pullThroughTTL {
		return json.Marshal(s.toResponse(existing))
	}

	// Chunked reservation: unknown size reserves one chunk before
	// the fetch and grows to the real size, so a small balance can
	// still fetch a small file (TRAFFIC-12).
	var credit *traffic.Credit
	if s.traffic != nil {
		var err error
		credit, err = s.traffic.NewCredit(ctx, owner, traffic.ChunkBytes)
		if err != nil {
			return nil, fmt.Errorf("%w: traffic: insufficient balance", core.ErrBadRequest)
		}
	}
	release := func() {
		if credit != nil {
			if rerr := credit.Release(ctx); rerr != nil {
				log.Printf("traffic: release cdn/fetch-external reservation: %v", rerr)
			}
		}
	}

	resp, err := s.fetcher.Get(ctx, body.URL, s.maxFetchBytes)
	if err != nil {
		release()
		// Never echo the URL (signed query) in the error.
		return nil, fmt.Errorf("%w: fetch failed", core.ErrBadRequest)
	}
	data := resp.Body
	if len(data) == 0 {
		release()
		return nil, fmt.Errorf("%w: source returned an empty body", core.ErrBadRequest)
	}
	if credit != nil {
		if err := credit.Consume(ctx, int64(len(data))); err != nil {
			release()
			return nil, fmt.Errorf("%w: traffic: insufficient balance", core.ErrBadRequest)
		}
	}
	// Content type from the bytes, never the origin's claim.
	contentType := http.DetectContentType(data)
	filename := filenameFromURL(body.URL)

	meta, err := s.store.SaveWithOwner(data, filename, contentType, body.URL, owner)
	if err != nil {
		release()
		if errors.Is(err, ErrQuotaExceeded) {
			return nil, fmt.Errorf("%w: storage quota exceeded", core.ErrBadRequest)
		}
		return nil, err
	}
	var reportID string
	if s.traffic != nil {
		rep, rerr := s.traffic.Record(ctx, traffic.Operation{
			ReportID: credit.OperationID(), OperationID: credit.OperationID(),
			ReservationIDs: credit.ReservationIDs(),
			Owner:          owner, KeyID: keyID, Service: "cdn", Endpoint: "fetch-external",
			Legs: []traffic.LegBytes{{Leg: traffic.LegExternalDownload, Bytes: int64(len(data))}},
		})
		reportID = rep.ReportID
		if rerr != nil {
			release()
			return nil, rerr
		}
	}
	if credit != nil {
		if serr := credit.Settle(ctx); serr != nil {
			log.Printf("traffic: settle cdn/fetch-external: %v", serr)
			if s.traffic != nil {
				_ = s.traffic.NoteSettleError(ctx, reportID, serr)
			}
		}
	}
	return json.Marshal(s.toResponse(meta))
}

func filenameFromURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "file"
	}
	name := path.Base(u.Path)
	if name == "" || name == "." || name == "/" {
		return "file"
	}
	return name
}
