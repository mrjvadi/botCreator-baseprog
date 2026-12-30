package cdn

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

// Config combines this service's own typed settings with the runtime
// handles main.go builds once — see currency's Config for the
// convention this follows. Store is built in New() from cfg.DataDir,
// not injected, since nothing else in this platform needs to share it.
type Config struct {
	platformconfig.CDNConfig
}

type Service struct {
	store         *Store
	http          *http.Client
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
		store:         store,
		http:          &http.Client{Timeout: cfg.FetchTimeout},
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
		return json.Marshal(s.toResponse(existing))
	}

	// s.http's own Timeout (cfg.FetchTimeout) bounds this request — no
	// separate context deadline needed on top of it.
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, body.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: invalid url: %v", core.ErrBadRequest, err)
	}
	resp, err := s.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("cdn: fetch %q: %w", body.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cdn: fetch %q: unexpected status %d", body.URL, resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, s.maxFetchBytes+1))
	if err != nil {
		return nil, fmt.Errorf("cdn: read %q: %w", body.URL, err)
	}
	if int64(len(data)) > s.maxFetchBytes {
		return nil, fmt.Errorf("%w: %q is larger than the %dMB limit", core.ErrBadRequest, body.URL, s.maxFetchBytes>>20)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("%w: %q returned an empty body", core.ErrBadRequest, body.URL)
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = http.DetectContentType(data)
	}
	filename := filenameFromURL(body.URL)

	meta, err := s.store.Save(data, filename, contentType, body.URL)
	if err != nil {
		return nil, err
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
