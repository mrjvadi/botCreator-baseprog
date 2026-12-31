package cdn

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"path"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/safehttp"
	"baseprog/internal/platform/traffic"
)

// Config combines this service's own typed settings with the runtime
// handles main.go builds once — see currency's Config for the
// convention this follows. Store is built in New() from cfg.DataDir,
// not injected, since nothing else in this platform needs to share it.
type Config struct {
	platformconfig.CDNConfig
	Traffic *traffic.Recorder // usage-report recorder; nil = queue-less (tests)
}

type Service struct {
	traffic       *traffic.Recorder
	store         *Store
	fetcher       *safehttp.Client
	publicBaseURL string
	maxFetchBytes int64
}

func New(cfg Config) *Service {
	store, err := NewStore(cfg.DataDir)
	if err != nil {
		// Matches currency's own "Redis unavailable is fatal" precedent:
		// this service has exactly one job, and a storage dir it can't
		// create/write makes every endpoint meaningless, not degraded.
		panic(fmt.Sprintf("cdn: %v", err))
	}
	return &Service{
		traffic:       cfg.Traffic,
		store:         store,
		fetcher:       safehttp.NewClient(safehttp.Config{Timeout: cfg.FetchTimeout, UserAgent: "BaseProgCDN/1.0"}),
		publicBaseURL: cfg.PublicBaseURL,
		maxFetchBytes: int64(cfg.MaxUploadMB) << 20,
	}
}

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

// url builds the permanent link a response returns.
func (s *Service) url(m Meta) string {
	return fmt.Sprintf("%s/f/%s/%s", s.publicBaseURL, m.ID, m.Filename)
}

type metaResponse struct {
	Meta
	URL string `json:"url"`
}

func (s *Service) toResponse(m Meta) metaResponse {
	return metaResponse{Meta: m, URL: s.url(m)}
}

// list returns every stored file, newest first.
func (s *Service) list(ctx context.Context, req []byte) ([]byte, error) {
	files, err := s.store.List()
	if err != nil {
		return nil, err
	}
	out := make([]metaResponse, len(files))
	for i, m := range files {
		out[i] = s.toResponse(m)
	}
	return json.Marshal(map[string]any{"count": len(out), "files": out})
}

// get returns one file's metadata (never its bytes — see rawserver.go
// for the actual download path). Request: {"id": "..."}.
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
	meta, err := s.store.GetMeta(body.ID)
	if err == ErrNotFound {
		return nil, fmt.Errorf("%w: unknown id %q", core.ErrNotFound, body.ID)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(s.toResponse(meta))
}

// delete removes one file. Idempotent, same as Store.Delete: deleting an
// id that never existed is not an error. Request: {"id": "..."}.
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
	if err := s.store.Delete(body.ID); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"deleted": true, "id": body.ID})
}

// fetchExternal is the pull-through cache: give it a URL once, it
// downloads and stores a local copy (skipped if this exact URL is
// already cached — see Store.FindBySourceURL), and returns a permanent
// cdn.ir404.site link any caller can use from then on instead of
// re-hitting the original origin. Request: {"url": "https://..."}.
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

	if existing, ok, err := s.store.FindBySourceURL(body.URL); err != nil {
		return nil, err
	} else if ok {
		// Cache hit: no external-download leg exists; only the delivery
		// leg is measured, by the transport (TRAFFIC-03).
		return json.Marshal(s.toResponse(existing))
	}
	owner, keyID := traffic.OwnerFromContext(ctx)
	// Fail-closed reservation gate when enforcement is on (TRAFFIC-12);
	// shadow mode is a no-op until CreatorBot implements reserve.
	binding, reservation, err := s.traffic.ReserveBefore(ctx, owner, s.maxFetchBytes)
	if err != nil {
		return nil, fmt.Errorf("%w: traffic: %v", core.ErrBadRequest, err)
	}

	// SSRF-safe fetch (LAW-EDGE-09): the shared safehttp client blocks
	// private/reserved targets, credentials, non-standard ports, and
	// re-validates redirects; limit enforces the size cap.
	release := func() {
		if rerr := s.traffic.ReleaseReservation(ctx, binding, reservation); rerr != nil {
			log.Printf("traffic: release cdn/fetch-external reservation: %v", rerr)
		}
	}
	resp, err := s.fetcher.Get(ctx, body.URL, s.maxFetchBytes)
	if err != nil {
		release()
		return nil, fmt.Errorf("%w: fetch: %v", core.ErrBadRequest, err)
	}
	data := resp.Body
	if len(data) == 0 {
		release()
		return nil, fmt.Errorf("%w: %q returned an empty body", core.ErrBadRequest, body.URL)
	}
	contentType := resp.ContentType
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	filename := filenameFromURL(body.URL)

	meta, err := s.store.SaveWithOwner(data, filename, contentType, body.URL, owner)
	if err != nil {
		release()
		return nil, err
	}
	// External-download leg: real payload bytes pulled from the source,
	// separate from the delivery leg the transport measures for the
	// response to the project (TRAFFIC-03). Payload only, no headers.
	var reportID string
	if s.traffic != nil {
		var reservationIDs []string
		if reservation != "" {
			reservationIDs = []string{reservation}
		}
		rep, rerr := s.traffic.Record(ctx, traffic.Operation{
			ReportID: binding.ReportID, OperationID: binding.OperationID,
			ReservationIDs: reservationIDs,
			Owner:          owner, KeyID: keyID, Service: "cdn", Endpoint: "fetch-external",
			Legs: []traffic.LegBytes{{Leg: traffic.LegExternalDownload, Bytes: int64(len(data))}},
		})
		reportID = rep.ReportID
		if rerr != nil {
			release()
			return nil, rerr
		}
	}
	// Settle the external-download leg (the delivery leg is settled
	// by the transport credit). Failure is logged and recorded on
	// the report, never ignored.
	if serr := s.traffic.SettleReservation(ctx, binding, reservation, int64(len(data))); serr != nil {
		log.Printf("traffic: settle cdn/fetch-external: %v", serr)
		if s.traffic != nil {
			_ = s.traffic.NoteSettleError(ctx, reportID, serr)
		}
	}
	return json.Marshal(s.toResponse(meta))
}

// filenameFromURL takes the last path segment of a URL as a display
// filename ("https://example.com/a/b/photo.jpg" -> "photo.jpg"), falling
// back to "file" for a URL with no usable segment (a bare domain, or one
// ending in "/") rather than leaving it empty.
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
