package chart

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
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
type iconStore struct {
	urls map[string]string
	http *http.Client

	mu     sync.RWMutex
	cached map[string]string // symbol -> data URI, "" meaning "tried and failed"
}

func newIconStore(path string, timeout time.Duration) *iconStore {
	s := &iconStore{
		urls:   loadIconURLs(path),
		http:   &http.Client{Timeout: timeout},
		cached: make(map[string]string),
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
	for symbol, url := range file.Icons {
		if url = strings.TrimSpace(url); url != "" {
			out[normalizeSymbol(symbol)] = url
		}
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
	uri, known := s.cached[symbol]
	s.mu.RUnlock()
	if known {
		return uri
	}

	url, ok := s.urls[symbol]
	if !ok {
		s.remember(symbol, "")
		return ""
	}
	uri = s.fetch(ctx, url)
	s.remember(symbol, uri)
	return uri
}

func (s *iconStore) remember(symbol, uri string) {
	s.mu.Lock()
	s.cached[symbol] = uri
	s.mu.Unlock()
}

func (s *iconStore) fetch(ctx context.Context, url string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := s.http.Do(req)
	if err != nil {
		log.Printf("chart: icon %s unavailable (%v)", url, err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("chart: icon %s returned %s", url, resp.Status)
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxIconBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxIconBytes {
		return ""
	}
	return fmt.Sprintf("data:%s;base64,%s", iconContentType(resp, data), base64.StdEncoding.EncodeToString(data))
}

// iconContentType trusts the CDN's own Content-Type when it gives a usable
// one, and otherwise sniffs the bytes. The sniff matters: these URLs end
// in "/file" with no extension, and an SVG served as a generic
// octet-stream would be embedded under a type resvg refuses to decode.
func iconContentType(resp *http.Response, data []byte) string {
	if ct := strings.TrimSpace(strings.SplitN(resp.Header.Get("Content-Type"), ";", 2)[0]); strings.HasPrefix(ct, "image/") {
		return ct
	}
	if sniffed := http.DetectContentType(data); strings.HasPrefix(sniffed, "image/") {
		return sniffed
	}
	// DetectContentType does not recognise SVG at all, so this is the one
	// format worth checking for by hand.
	if head := strings.ToLower(string(data[:min(len(data), 256)])); strings.Contains(head, "<svg") {
		return "image/svg+xml"
	}
	return ""
}
