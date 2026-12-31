package chart

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"baseprog/internal/platform/safehttp"
	"time"
)

// onePixelPNG is a real, minimal PNG — enough for content sniffing to
// recognise it as an image the way the CDN's own bytes would be.
var onePixelPNG = []byte{
	0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a,
	0, 0, 0, 0x0d, 'I', 'H', 'D', 'R',
	0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0, 0x1f, 0x15, 0xc4, 0x89,
	0, 0, 0, 0x0a, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0, 1, 0, 0, 5, 0, 1,
	0x0d, 0x0a, 0x2d, 0xb4, 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82,
}

func newTestIconStore(path string, timeout time.Duration) *iconStore {
	s := newIconStore(path, timeout)
	s.fetcher = safehttp.NewClientForTest(safehttp.Config{Timeout: timeout})
	return s
}

func writeIconTable(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "icons.yaml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestIconStore_FetchesOnceAndCaches: the URLs are immutable, so an icon
// fetched once is correct forever — and a card must not pay an HTTP round
// trip on every render.
func TestIconStore_FetchesOnceAndCaches(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "image/png")
		w.Write(onePixelPNG)
	}))
	defer srv.Close()

	s := newTestIconStore(writeIconTable(t, "icons:\n  usd: "+srv.URL+"/usd\n"), time.Second)

	first := s.dataURI(context.Background(), "usd")
	if !strings.HasPrefix(first, "data:image/png;base64,") {
		t.Fatalf("got %q, want an inline PNG data URI", first)
	}
	for range 5 {
		if got := s.dataURI(context.Background(), "USD"); got != first { // also covers case folding
			t.Errorf("cached lookup returned something different: %q", got)
		}
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("fetched %d times, want 1", n)
	}
}

// TestIconStore_EveryFailureIsJustNoIcon — nothing about an icon may fail
// a chart.
func TestIconStore_EveryFailureIsJustNoIcon(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/huge":
			w.Header().Set("Content-Type", "image/png")
			w.Write(make([]byte, maxIconBytes+1))
		case "/empty":
			w.Header().Set("Content-Type", "image/png")
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	s := newTestIconStore(writeIconTable(t, strings.Join([]string{
		"icons:",
		"  a: " + srv.URL + "/missing",
		"  b: " + srv.URL + "/huge",
		"  c: " + srv.URL + "/empty",
		"  d: http://127.0.0.1:1/unreachable",
		"  e: ''",
	}, "\n")+"\n"), 500*time.Millisecond)

	for _, symbol := range []string{"a", "b", "c", "d", "e", "not-in-the-table"} {
		if got := s.dataURI(context.Background(), symbol); got != "" {
			t.Errorf("%s: got %q, want no icon", symbol, got[:min(len(got), 40)])
		}
	}
}

// TestIconStore_RemembersFailures: a symbol with no icon must not cost an
// HTTP round trip on every single render of that symbol.
func TestIconStore_RemembersFailures(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	s := newTestIconStore(writeIconTable(t, "icons:\n  usd: "+srv.URL+"/x\n"), time.Second)
	for range 5 {
		s.dataURI(context.Background(), "usd")
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("retried a known-missing icon %d times, want 1 attempt", n)
	}
}

// TestIconStore_MissingOrMalformedTableIsNotFatal — the cards render, just
// without pictures.
func TestIconStore_MissingOrMalformedTableIsNotFatal(t *testing.T) {
	for _, path := range []string{
		"",
		filepath.Join(t.TempDir(), "does-not-exist.yaml"),
		writeIconTable(t, "icons: [not, a, map]"),
	} {
		s := newIconStore(path, time.Second)
		if got := s.dataURI(context.Background(), "usd"); got != "" {
			t.Errorf("path %q: got an icon from nothing", path)
		}
	}
}

// TestIconStore_SniffsSVGServedWithoutAType: the CDN's URLs end in "/file"
// with no extension, and Go's own sniffer does not recognise SVG at all —
// so an SVG served as octet-stream would be embedded under a type the
// rasterizer refuses.
func TestIconStore_SniffsSVGServedWithoutAType(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" width="8" height="8"><rect width="8" height="8"/></svg>`))
	}))
	defer srv.Close()

	s := newTestIconStore(writeIconTable(t, "icons:\n  eur: "+srv.URL+"/file\n"), time.Second)
	if got := s.dataURI(context.Background(), "eur"); !strings.HasPrefix(got, "data:image/svg+xml;base64,") {
		t.Errorf("got %q, want the SVG recognised despite the generic content type", got[:min(len(got), 60)])
	}
}

// TestIconStore_ConcurrentLookupsAreSafe — every render goes through this,
// and renders run in parallel.
func TestIconStore_ConcurrentLookupsAreSafe(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(onePixelPNG)
	}))
	defer srv.Close()

	s := newTestIconStore(writeIconTable(t, "icons:\n  usd: "+srv.URL+"/a\n  eur: "+srv.URL+"/b\n"), time.Second)
	var wg sync.WaitGroup
	for range 40 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.dataURI(context.Background(), "usd")
			s.dataURI(context.Background(), "eur")
			s.dataURI(context.Background(), "unknown")
		}()
	}
	wg.Wait()
}

// TestIconTable_CoversTheSymbolsThatMatter guards the shipped file: it is
// generated, so the risk is it being truncated or emptied by a bad
// regeneration, not a single wrong entry.
func TestIconTable_CoversTheSymbolsThatMatter(t *testing.T) {
	urls := loadIconURLs("../../../../config/chart-icons.yaml")
	if len(urls) < 100 {
		t.Fatalf("the shipped icon table has %d entries — it looks truncated", len(urls))
	}
	for _, symbol := range []string{"usd", "eur", "gold18", "coin_emami", "bitcoin", "tether"} {
		if urls[symbol] == "" {
			t.Errorf("no icon for %s, which is one of the most-requested symbols", symbol)
		}
	}
	for symbol, url := range urls {
		if !strings.HasPrefix(url, "https://") {
			t.Errorf("%s points at %q — every icon must be an https platform-CDN link", symbol, url)
		}
	}
}
