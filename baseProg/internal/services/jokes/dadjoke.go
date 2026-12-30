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
			out[id] = Joke{ID: id, Text: text, Language: "en", Category: "dad-joke", Safe: true, Source: "icanhazdadjoke", License: dadJokeLicense, UpdatedAt: now}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if p.userAgent != "" {
		req.Header.Set("User-Agent", p.userAgent)
	}
	resp, err := p.http.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}
