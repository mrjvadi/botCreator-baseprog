// Package cdn is this platform's single file-caching/CDN hub —
// cdn.ir404.site's origin. Two kinds of content, one service, matching
// what was actually asked for: (1) direct uploads (a caller sends bytes,
// gets back a permanent link) and (2) a pull-through cache for external
// URLs (give it a URL once, it fetches and stores a local copy, so any
// project on this platform — or a NATS client anywhere else — can ask
// "do we already have this cached?" without re-fetching the origin
// itself every time). Every other service in this family (antispam,
// MarketRateBot, ...) that needs to hand off a file for permanent,
// CDN-backed hosting is meant to go through this one service, not grow
// its own storage.
//
// list/get/delete/fetch-external are normal JSON request-reply
// endpoints — reachable over NATS (svc.v1.cdn.*) and HTTP (/v1/cdn/*)
// exactly like every other service, via core.Service. Actual file bytes
// (upload and download) don't fit that JSON-envelope transport at all,
// so those two live on rawserver.go's own small HTTP listener instead —
// see that file's doc comment for why.
package cdn

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var ErrNotFound = errors.New("cdn: file not found")

// Meta is one stored file's metadata, kept as a JSON sidecar next to the
// raw bytes so serving/listing never needs to re-sniff content type or
// re-derive the original filename.
type Meta struct {
	ID          string    `json:"id"`
	Filename    string    `json:"filename"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	SourceURL   string    `json:"source_url,omitempty"` // set only for a fetch-external result — empty for a direct upload
	Owner       string    `json:"owner,omitempty"`      // credential owner that uploaded/fetched it; serve traffic is attributed here (TRAFFIC-05)
	UploadedAt  time.Time `json:"uploaded_at"`
}

// Store keeps every file under dir/<first 2 hex chars>/<id> (plus
// <id>.json for Meta) — the two-char split keeps any single directory
// from accumulating an unbounded number of entries as the cache grows.
type Store struct {
	dir string
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("cdn: create storage dir: %w", err)
	}
	return &Store{dir: dir}, nil
}

// newID returns a 32-char random hex string — unguessable, so a file's
// URL is the only way to reach it (no auth on GET, by design: that's
// what makes it usable as a CDN link at all), and collisions are
// astronomically unlikely (16 random bytes).
func newID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("cdn: generate id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// validID accepts only ids newID mints: exactly 32 lowercase hex chars.
// Anything else (../, slashes, absolute paths) can never reach the
// filesystem (LAW-EDGE-09 traversal fix).
func validID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s *Store) paths(id string) (dataPath, metaPath string, err error) {
	if !validID(id) {
		return "", "", fmt.Errorf("cdn: invalid id %q", id)
	}
	sub := filepath.Join(s.dir, id[:2])
	return filepath.Join(sub, id), filepath.Join(sub, id+".json"), nil
}

// Save writes data under a freshly generated id and returns its Meta.
// contentType/filename/sourceURL are exactly what the caller supplies —
// Save itself doesn't inspect the bytes; sourceURL is "" for a direct
// upload, or the origin URL for a fetch-external result.
func (s *Store) Save(data []byte, filename, contentType, sourceURL string) (Meta, error) {
	return s.SaveWithOwner(data, filename, contentType, sourceURL, "")
}

// SaveWithOwner is Save with the credential owner recorded on the file.
func (s *Store) SaveWithOwner(data []byte, filename, contentType, sourceURL, owner string) (Meta, error) {
	id, err := newID()
	if err != nil {
		return Meta{}, err
	}
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return Meta{}, err
	}
	if err := os.MkdirAll(filepath.Dir(dataPath), 0o755); err != nil {
		return Meta{}, fmt.Errorf("cdn: create shard dir: %w", err)
	}
	if err := os.WriteFile(dataPath, data, 0o644); err != nil {
		return Meta{}, fmt.Errorf("cdn: write file: %w", err)
	}
	meta := Meta{
		ID:          id,
		Filename:    filename,
		ContentType: contentType,
		Size:        int64(len(data)),
		SourceURL:   sourceURL,
		Owner:       owner,
		UploadedAt:  time.Now().UTC(),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		os.Remove(dataPath)
		return Meta{}, fmt.Errorf("cdn: marshal meta: %w", err)
	}
	if err := os.WriteFile(metaPath, metaBytes, 0o644); err != nil {
		os.Remove(dataPath)
		return Meta{}, fmt.Errorf("cdn: write meta: %w", err)
	}
	return meta, nil
}

// Open returns one file's raw path (for http.ServeFile, which handles
// Range/If-Modified-Since correctly on its own — reading the whole file
// into memory here would defeat that for large videos) and its Meta.
func (s *Store) Open(id string) (path string, meta Meta, err error) {
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return "", Meta{}, err
	}
	metaBytes, err := os.ReadFile(metaPath)
	if errors.Is(err, os.ErrNotExist) {
		return "", Meta{}, ErrNotFound
	}
	if err != nil {
		return "", Meta{}, fmt.Errorf("cdn: read meta: %w", err)
	}
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return "", Meta{}, fmt.Errorf("cdn: decode meta: %w", err)
	}
	if _, err := os.Stat(dataPath); errors.Is(err, os.ErrNotExist) {
		return "", Meta{}, ErrNotFound
	}
	return dataPath, meta, nil
}

// GetMeta is Open without the raw path — what the JSON `get` endpoint
// uses, since it only ever returns metadata, never bytes.
func (s *Store) GetMeta(id string) (Meta, error) {
	_, meta, err := s.Open(id)
	return meta, err
}

// FindBySourceURL returns the existing cached copy of url, if any — the
// core of "pull-through": fetch-external checks this first so asking
// for the same external URL twice doesn't re-download and re-store it.
// A linear scan over List is fine at this project's scale (matches
// ARCHITECTURE.md's own standing "don't add infra ahead of a proven
// need" reasoning elsewhere in this platform); revisit if the catalog
// ever grows large enough for that to matter.
func (s *Store) FindBySourceURL(url string) (Meta, bool, error) {
	all, err := s.List()
	if err != nil {
		return Meta{}, false, err
	}
	for _, m := range all {
		if m.SourceURL == url {
			return m, true, nil
		}
	}
	return Meta{}, false, nil
}

// Delete removes both the file and its metadata. Deleting an id that
// doesn't exist is not an error — same "delete is idempotent" contract
// as this platform's other CRUD endpoints (see currency's SymbolStore).
func (s *Store) Delete(id string) error {
	dataPath, metaPath, err := s.paths(id)
	if err != nil {
		return err
	}
	if err := os.Remove(dataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cdn: delete file: %w", err)
	}
	if err := os.Remove(metaPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cdn: delete meta: %w", err)
	}
	return nil
}

// List returns every stored file's Meta, newest first.
func (s *Store) List() ([]Meta, error) {
	shards, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, fmt.Errorf("cdn: list storage dir: %w", err)
	}
	var out []Meta
	for _, shard := range shards {
		if !shard.IsDir() {
			continue
		}
		entries, err := os.ReadDir(filepath.Join(s.dir, shard.Name()))
		if err != nil {
			continue
		}
		for _, e := range entries {
			if filepath.Ext(e.Name()) != ".json" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(s.dir, shard.Name(), e.Name()))
			if err != nil {
				continue
			}
			var m Meta
			if json.Unmarshal(b, &m) == nil {
				out = append(out, m)
			}
		}
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].UploadedAt.After(out[j-1].UploadedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}
