package cdn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"baseprog/internal/core"
	"baseprog/internal/platform/safehttp"
)

func testService(t *testing.T) *Service {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return &Service{
		store:         store,
		fetcher:       safehttp.NewClient(safehttp.Config{Timeout: 5 * time.Second, AllowPrivate: true, AllowAnyPort: true}), // tests only
		publicBaseURL: "https://cdn.ir404.site",
		maxFetchBytes: 10 << 20,
	}
}

func TestServiceIdentity(t *testing.T) {
	s := testService(t)
	if s.Name() != "cdn" || s.Version() != "v1" {
		t.Fatalf("Name/Version = %q/%q", s.Name(), s.Version())
	}
	if s.Agents() != nil {
		t.Fatal("expected no agents")
	}
	names := map[string]bool{}
	for _, ep := range s.Endpoints() {
		names[ep.Name] = true
	}
	for _, want := range []string{"list", "get", "delete", "fetch-external"} {
		if !names[want] {
			t.Errorf("missing endpoint %q", want)
		}
	}
}

func TestGetRequiresID(t *testing.T) {
	s := testService(t)
	if _, err := s.get(context.Background(), []byte(`{}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func TestGetUnknownIDIsNotFound(t *testing.T) {
	s := testService(t)
	_, err := s.get(context.Background(), []byte(`{"id":"deadbeefdeadbeefdeadbeefdeadbeef"}`))
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("err = %v, want core.ErrNotFound", err)
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	s := testService(t)
	raw, err := s.delete(context.Background(), []byte(`{"id":"deadbeefdeadbeefdeadbeefdeadbeef"}`))
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	var out map[string]any
	json.Unmarshal(raw, &out)
	if out["deleted"] != true {
		t.Fatalf("unexpected response: %s", raw)
	}
}

func TestListReflectsSavedFiles(t *testing.T) {
	s := testService(t)
	if _, err := s.store.Save([]byte("hi"), "a.txt", "text/plain", ""); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := s.list(context.Background(), nil)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	var out struct {
		Count int            `json:"count"`
		Files []metaResponse `json:"files"`
	}
	json.Unmarshal(raw, &out)
	if out.Count != 1 || len(out.Files) != 1 {
		t.Fatalf("unexpected list response: %s", raw)
	}
	if out.Files[0].URL == "" {
		t.Fatalf("expected a URL on the listed file, got %+v", out.Files[0])
	}
}

func TestFetchExternalRequiresURL(t *testing.T) {
	s := testService(t)
	if _, err := s.fetchExternal(context.Background(), []byte(`{}`)); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("err = %v, want core.ErrBadRequest", err)
	}
}

func TestFetchExternalDownloadsAndCaches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("fake-png-bytes"))
	}))
	defer srv.Close()

	s := testService(t)
	raw, err := s.fetchExternal(context.Background(), []byte(`{"url":"`+srv.URL+`/pic.png"}`))
	if err != nil {
		t.Fatalf("fetchExternal: %v", err)
	}
	var resp metaResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Size != int64(len("fake-png-bytes")) || resp.ContentType != "image/png" || resp.SourceURL != srv.URL+"/pic.png" {
		t.Fatalf("unexpected meta: %+v", resp)
	}
	if resp.Filename != "pic.png" {
		t.Errorf("filename = %q, want pic.png", resp.Filename)
	}

	// A second fetch of the exact same URL must reuse the cached copy,
	// not re-download and mint a new id.
	raw2, err := s.fetchExternal(context.Background(), []byte(`{"url":"`+srv.URL+`/pic.png"}`))
	if err != nil {
		t.Fatalf("second fetchExternal: %v", err)
	}
	var resp2 metaResponse
	json.Unmarshal(raw2, &resp2)
	if resp2.ID != resp.ID {
		t.Fatalf("expected the same cached id on a repeat fetch, got %q then %q", resp.ID, resp2.ID)
	}
}

func TestFetchExternalRejectsNon200(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	s := testService(t)
	if _, err := s.fetchExternal(context.Background(), []byte(`{"url":"`+srv.URL+`/missing.png"}`)); err == nil {
		t.Fatal("expected an error for a non-200 origin response")
	}
}

func TestFilenameFromURL(t *testing.T) {
	cases := map[string]string{
		"https://example.com/a/b/photo.jpg": "photo.jpg",
		"https://example.com/":              "file",
		"https://example.com":               "file",
		"not a url at all %zz":              "file",
	}
	for in, want := range cases {
		if got := filenameFromURL(in); got != want {
			t.Errorf("filenameFromURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// LAW-EDGE-09: production fetcher rejects SSRF targets.
func TestFetchExternalRejectsPrivateTargets(t *testing.T) {
	s := testService(t)
	s.fetcher = safehttp.NewClient(safehttp.Config{Timeout: 5 * time.Second})
	for _, u := range []string{"http://127.0.0.1/admin", "http://169.254.169.254/latest/meta-data", "https://user:pass@example.com/x", "file:///etc/passwd"} {
		if _, err := s.fetchExternal(context.Background(), []byte(`{"url":"`+u+`"}`)); err == nil {
			t.Fatalf("fetchExternal(%q) accepted, want SSRF rejection", u)
		}
	}
}
