package fortune

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/providerhttp"
)

// Hafez's poet id and ghazals-category id in Ganjoor's own numbering,
// verified empirically against the live API (GET /api/ganjoor/poets,
// then /api/ganjoor/poet/2): poet id 2 is "حافظ شیرازی", and its
// children include category id 24, "غزلیات" (ghazals) — 495 poems as of
// this build. These are stable identifiers for this specific, canonical
// collection (plans/010: "preserve poet/book/ghazal ordering and
// attribution"), not something a deployment would ever want to
// reconfigure, so unlike the API base URL they're not env vars.
const (
	ganjoorGhazalCatID = 24
	ganjoorSiteBaseURL = "https://ganjoor.net"
)

// ganjoorClient talks to Ganjoor's public read API (api.ganjoor.net).
// Ganjoor also publishes an open git export of this same content
// (github.com/ganjoor/ganjoor-data) for offline/bulk use, but the live
// API is simpler to keep in sync incrementally and is what this client
// uses.
type ganjoorClient struct {
	baseURL     string
	http        *http.Client
	concurrency int
	retryBase   time.Duration
	mu          sync.Mutex
	lastRequest time.Time
}

func (c *ganjoorClient) waitRate(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	slot := c.lastRequest.Add(100 * time.Millisecond)
	if slot.Before(now) {
		slot = now
	}
	c.lastRequest = slot
	c.mu.Unlock()
	return providerhttp.Wait(ctx, time.Until(slot))
}

type ganjoorCatPoem struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
}

type ganjoorCatResponse struct {
	Cat struct {
		Poems []ganjoorCatPoem `json:"poems"`
	} `json:"cat"`
}

type ganjoorVerse struct {
	VOrder int    `json:"vOrder"`
	Text   string `json:"text"`
}

type ganjoorPoemResponse struct {
	ID      int            `json:"id"`
	Title   string         `json:"title"`
	FullURL string         `json:"fullUrl"`
	Verses  []ganjoorVerse `json:"verses"`
}

// listGhazals returns the ordered table of contents for Hafez's ghazals
// (id + title only, no verse text) — Ganjoor already returns these in
// the divan's canonical order, which callers preserve via slice index.
func (c *ganjoorClient) listGhazals(ctx context.Context) ([]ganjoorCatPoem, error) {
	var resp ganjoorCatResponse
	if err := c.getJSON(ctx, fmt.Sprintf("/api/ganjoor/cat/%d", ganjoorGhazalCatID), &resp); err != nil {
		return nil, fmt.Errorf("ganjoor: list ghazals: %w", err)
	}
	if len(resp.Cat.Poems) == 0 {
		return nil, fmt.Errorf("ganjoor: empty ghazal list")
	}
	return resp.Cat.Poems, nil
}

// fetchPoem fetches one ghazal's full verse text and metadata.
func (c *ganjoorClient) fetchPoem(ctx context.Context, id int) (ganjoorPoemResponse, error) {
	var resp ganjoorPoemResponse
	if err := c.getJSON(ctx, fmt.Sprintf("/api/ganjoor/poem/%d", id), &resp); err != nil {
		return ganjoorPoemResponse{}, fmt.Errorf("ganjoor: poem %d: %w", id, err)
	}
	if resp.ID != id || len(resp.Verses) == 0 || strings.TrimSpace(resp.Title) == "" {
		return ganjoorPoemResponse{}, fmt.Errorf("ganjoor: poem %d: malformed response", id)
	}
	nonEmpty := false
	for _, v := range resp.Verses {
		if strings.TrimSpace(v.Text) != "" {
			nonEmpty = true
		}
	}
	if !nonEmpty {
		return ganjoorPoemResponse{}, fmt.Errorf("ganjoor: poem %d: all verses empty", id)
	}
	return resp, nil
}

func (c *ganjoorClient) getJSON(ctx context.Context, path string, out any) error {
	if !providerhttp.ValidBase(c.baseURL, "api.ganjoor.net") {
		return fmt.Errorf("ganjoor base URL is not https on a known host")
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err := c.waitRate(ctx); err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.baseURL, "/")+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := providerhttp.Client(c.http).Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("ganjoor request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (5<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 5<<20 {
				return fmt.Errorf("ganjoor response too large")
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return json.Unmarshal(body, out)
			}
			last = fmt.Errorf("ganjoor unexpected status %d", resp.StatusCode)
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return last
			}
			if attempt < 2 {
				if err := providerhttp.Wait(ctx, providerhttp.RetryAfter(resp.Header)); err != nil {
					return err
				}
			}
		}
		if attempt < 2 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 200 * time.Millisecond
			}
			if err := providerhttp.Wait(ctx, delay*time.Duration(1<<attempt)); err != nil {
				return err
			}
		}
	}
	return last
}

// FetchAll fetches Hafez's full ghazal corpus: the table of contents,
// then every poem's verse text, with bounded concurrency (495
// individual requests would take minutes done serially). Deliberately
// ignores Ganjoor's own poemSummary/coupletSummary fields even though
// the API returns them — those are Ganjoor's own curated/generated
// modern content, whose license terms are unclear, unlike Hafez's own
// public-domain verse text (see plans/010's STOP condition on
// interpretation licensing and model.go's Interpretation doc comment).
func (c *ganjoorClient) FetchAll(ctx context.Context) (map[string]Fortune, error) {
	toc, err := c.listGhazals(ctx)
	if err != nil {
		return nil, err
	}
	concurrency := c.concurrency
	if concurrency <= 0 {
		concurrency = 8
	}
	if concurrency > 16 {
		concurrency = 16
	}

	type result struct {
		f   Fortune
		err error
	}
	sem := make(chan struct{}, concurrency)
	results := make(chan result, len(toc))
	var wg sync.WaitGroup
	for i, poem := range toc {
		wg.Add(1)
		go func(order int, poem ganjoorCatPoem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			detail, err := c.fetchPoem(ctx, poem.ID)
			if err != nil {
				results <- result{err: err}
				return
			}
			results <- result{f: normalizePoem(order, detail)}
		}(i+1, poem)
	}
	go func() { wg.Wait(); close(results) }()

	out := make(map[string]Fortune, len(toc))
	var firstErr error
	failed := 0
	for r := range results {
		if r.err != nil {
			failed++
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		out[r.f.ID] = r.f
	}
	log.Printf("fortune: ganjoor fetched %d of %d ghazals (%d failed)", len(out), len(toc), failed)
	if failed > 0 || len(out) != len(toc) {
		return nil, fmt.Errorf("ganjoor: incomplete sync: fetched %d of %d ghazals (%d failed), e.g. %w", len(out), len(toc), failed, firstErr)
	}
	return out, nil
}

// normalizePoem converts one Ganjoor poem response into a Fortune,
// ordering verses by vOrder (Ganjoor doesn't guarantee response order
// matches vOrder) and dropping blank lines.
func normalizePoem(order int, p ganjoorPoemResponse) Fortune {
	sorted := append([]ganjoorVerse(nil), p.Verses...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].VOrder < sorted[j].VOrder })
	verses := make([]string, 0, len(sorted))
	for _, v := range sorted {
		if t := strings.TrimSpace(v.Text); t != "" {
			verses = append(verses, t)
		}
	}
	title := strings.TrimSpace(p.Title)
	return Fortune{
		ID:          fmt.Sprintf("ganjoor-%d", p.ID),
		PoemID:      p.ID,
		Order:       order,
		Title:       title,
		Verses:      verses,
		Source:      "ganjoor",
		SourceURL:   validGanjoorURL(p.FullURL),
		License:     "public domain — کلاسیک فارسی، سرودهٔ حافظ شیرازی (قرن هشتم هجری)",
		ContentHash: canonicalHash(title, verses),
	}
}

func validGanjoorURL(full string) string {
	full = strings.TrimSpace(full)
	if full == "" || !strings.HasPrefix(full, "/") || strings.HasPrefix(full, "//") ||
		strings.Contains(full, "..") || strings.ContainsAny(full, " \t\r\n<>\"'@\\") {
		return ""
	}
	return ganjoorSiteBaseURL + full
}
