package chart

import (
	"context"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"baseprog/internal/platform/safehttp"
	"baseprog/internal/platform/traffic"
)

// iconStore turns a symbol into an inline image the SVG can carry.
//
// The pictures are already on this platform's CDN, so this is a fetch, not
// a render — but it has to end up INSIDE the SVG as a data URI, because
// resvg will not go to the network for an external href. Each icon is
// fetched once and kept: the URLs are immutable (the CDN stores a fetched
// source under a content-addressed id and never changes it), so there is
// nothing to invalidate and a cached icon is correct forever.
//
// Everything here is best-effort. A missing map, an unreachable CDN, an
// unknown symbol: the card renders without an icon. None of it can fail a
// chart.
type iconEntry struct {
	uri     string
	expires time.Time // zero = success, kept; failure retries after TTL
}

type iconStore struct {
	urls    map[string]string
	fetcher *safehttp.Client
	traffic *traffic.Recorder

	mu     sync.RWMutex
	cached map[string]iconEntry
}

const (
	iconFailureTTL = 5 * time.Minute
	maxIconCache   = 1024
)

func newIconStore(path string, timeout time.Duration) *iconStore {
	s := &iconStore{
		urls:    loadIconURLs(path),
		fetcher: safehttp.NewClient(safehttp.Config{Timeout: timeout, UserAgent: "BaseProgChart/1.0"}),
		cached:  make(map[string]iconEntry),
	}
	log.Printf("chart: %d symbol icons available", len(s.urls))
	return s
}

// loadIconURLs reads the symbol -> CDN URL table. A missing or malformed
// file means no icons, logged once — never a failed startup, since a card
// without an icon is still a perfectly good card.
func loadIconURLs(path string) map[string]string {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("chart: no icon table at %s (%v) — cards will render without icons", path, err)
		return nil
	}
	var file struct {
		Icons map[string]string `yaml:"icons"`
	}
	if err := yaml.Unmarshal(raw, &file); err != nil {
		log.Printf("chart: icon table at %s is malformed (%v) — cards will render without icons", path, err)
		return nil
	}
	out := make(map[string]string, len(file.Icons))
	for symbol, raw := range file.Icons {
		raw = strings.TrimSpace(raw)
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"))) {
			continue // icon table is https-only (loopback http is test-only)
		}
		out[normalizeSymbol(symbol)] = raw
	}
	return out
}

// maxIconBytes caps what will be embedded. An icon is a small flag or coin
// image; anything substantially bigger is either the wrong URL or would
// bloat every PNG it appears on, and skipping it is better than either.
const maxIconBytes = 256 << 10

// dataURI returns symbol's icon as an inline data URI, or "" if there
// isn't one to be had. Safe to call concurrently; a symbol that failed
// once is remembered as failed rather than retried on every render.
func (s *iconStore) dataURI(ctx context.Context, symbol string) string {
	symbol = normalizeSymbol(symbol)

	s.mu.RLock()
	entry, known := s.cached[symbol]
	s.mu.RUnlock()
	if known && (entry.expires.IsZero() || time.Now().Before(entry.expires)) {
		return entry.uri
	}

	url, ok := s.urls[symbol]
	if !ok {
		s.remember(symbol, "")
		return ""
	}
	uri := s.fetch(ctx, url)
	s.remember(symbol, uri)
	return uri
}

func (s *iconStore) remember(symbol, uri string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cached) >= maxIconCache {
		for k, e := range s.cached {
			if !e.expires.IsZero() {
				delete(s.cached, k)
				break
			}
		}
		if len(s.cached) >= maxIconCache {
			return
		}
	}
	entry := iconEntry{uri: uri}
	if uri == "" {
		entry.expires = time.Now().Add(iconFailureTTL)
	}
	s.cached[symbol] = entry
}

func (s *iconStore) fetch(ctx context.Context, rawURL string) string {
	// safehttp only: private/reserved targets and unsafe redirects
	// are rejected by the shared client (CHART-10).
	resp, err := s.fetcher.Get(ctx, rawURL, maxIconBytes)
	if err != nil {
		log.Printf("chart: icon unavailable (%v)", err)
		return ""
	}
	data := resp.Body
	// The download leg counts on every outcome once bytes arrived,
	// not only on a usable icon; a record failure is logged
	// explicitly and the card still renders (with or without icon).
	if s.traffic != nil && len(data) > 0 {
		if _, err := s.traffic.Record(ctx, traffic.Operation{
			Owner: traffic.PlatformOwner, Service: "currency", Endpoint: "chart-icon",
			Legs: []traffic.LegBytes{{Leg: traffic.LegExternalDownload, Bytes: int64(len(data))}},
		}); err != nil {
			log.Printf("chart: record chart-icon traffic: %v", err)
		}
	}
	if len(data) == 0 || len(data) > maxIconBytes {
		return ""
	}
	ct := iconContentType(resp.ContentType, data)
	if ct == "" {
		return ""
	}
	return fmt.Sprintf("data:%s;base64,%s", ct, base64.StdEncoding.EncodeToString(data))
}

var iconTypeAllowlist = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true,
	"image/webp": true, "image/svg+xml": true,
}

// iconContentType accepts only allowlisted image types, from the
// header or from sniffing; a crafted header can never inject into
// the SVG data URI.
func iconContentType(header string, data []byte) string {
	if ct := strings.TrimSpace(strings.SplitN(header, ";", 2)[0]); iconTypeAllowlist[ct] {
		return ct
	}
	if sniffed := http.DetectContentType(data); iconTypeAllowlist[sniffed] {
		return sniffed
	}
	if head := strings.ToLower(string(data[:min(len(data), 256)])); strings.Contains(head, "<svg") {
		return "image/svg+xml"
	}
	return ""
}
