package jokes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"baseprog/internal/platform/providerhttp"
)

// dadJokeLicense documents this provider's actual terms rather than
// claiming a specific SPDX identifier we can't verify — same approach
// jokeAPILicense and movies.go's TMDB attribution string take.
const dadJokeLicense = "icanhazdadjoke.com public API (https://icanhazdadjoke.com/api) — free, unauthenticated API intended for redistributing individual jokes; see https://icanhazdadjoke.com/tos for full terms."

// dadJokeProvider fetches English "dad jokes" from icanhazdadjoke.com's
// public search endpoint. There is no bulk/dump endpoint, so this pages
// through /search (30 results per page, verified empirically) up to
// `pages` pages per sync cycle. icanhazdadjoke has no per-item safety
// metadata, but its whole catalog is explicitly family-friendly dad-joke
// content by editorial policy — see plan 009's "icanhazdadjoke as
// optional English clean-content enrichment" — so every result is marked
// Safe: true.
type dadJokeProvider struct {
	baseURL   string
	http      *http.Client
	userAgent string
	pages     int
}

func (p *dadJokeProvider) Name() string { return "icanhazdadjoke" }

type dadJokeSearchResult struct {
	ID   string `json:"id"`
	Joke string `json:"joke"`
}

type dadJokeSearchResponse struct {
	CurrentPage int                   `json:"current_page"`
	TotalPages  int                   `json:"total_pages"`
	Results     []dadJokeSearchResult `json:"results"`
}

func (p *dadJokeProvider) FetchAll(ctx context.Context) (map[string]Joke, error) {
	pages := p.pages
	if pages <= 0 {
		pages = 5
	}
	if pages > 20 {
		pages = 20
	}
	out := make(map[string]Joke)
	now := time.Now().UTC()
	for page := 1; page <= pages; page++ {
		reqURL := strings.TrimRight(p.baseURL, "/") + "/search?limit=30&page=" + strconv.Itoa(page)
		var resp dadJokeSearchResponse
		if err := p.getJSON(ctx, reqURL, &resp); err != nil {
			return nil, fmt.Errorf("page %d: %w", page, err)
		}
		for _, r := range resp.Results {
			text := strings.TrimSpace(r.Joke)
			if text == "" {
				continue
			}
			id := contentID("en", text)
			putJoke(out, Joke{ID: id, Text: text, Language: "en", Category: "dad-joke", Safe: true, Source: "icanhazdadjoke", License: dadJokeLicense, UpdatedAt: now})
		}
		if resp.TotalPages > 0 && page >= resp.TotalPages {
			break
		}
		if len(resp.Results) == 0 {
			break
		}
	}
	return out, nil
}

func (p *dadJokeProvider) getJSON(ctx context.Context, rawURL string, out any) error {
	if !providerhttp.ValidBase(p.baseURL, "icanhazdadjoke.com") {
		return fmt.Errorf("icanhazdadjoke: base URL is not https on a known host")
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		if p.userAgent != "" {
			req.Header.Set("User-Agent", p.userAgent)
		}
		resp, err := providerhttp.Client(p.http).Do(req)
		if err != nil {
			last = fmt.Errorf("icanhazdadjoke request failed")
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 2<<20 {
				return fmt.Errorf("icanhazdadjoke response too large")
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if err := json.Unmarshal(body, out); err != nil {
					return fmt.Errorf("icanhazdadjoke decode: %w", err)
				}
				return nil
			}
			last = fmt.Errorf("icanhazdadjoke unexpected status %d", resp.StatusCode)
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
			if err := providerhttp.Wait(ctx, 200*time.Millisecond*time.Duration(1<<attempt)); err != nil {
				return err
			}
		}
	}
	return last
}
