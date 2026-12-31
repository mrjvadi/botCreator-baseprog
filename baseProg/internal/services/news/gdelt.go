package news

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type gdeltProvider struct {
	feed  FeedConfig
	http  *safeHTTPClient
	limit int
}

func (p *gdeltProvider) Name() string { return p.feed.ID }

func (p *gdeltProvider) Discover(ctx context.Context) ([]Candidate, error) {
	resp, err := p.http.Get(ctx, p.feed.URL, maxDocumentBytes)
	if err != nil {
		return nil, fmt.Errorf("gdelt %s: %w", p.feed.ID, err)
	}
	var payload struct {
		Articles []struct{ URL, Title, Domain, Language, SourceCountry, Seendate string } `json:"articles"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		return nil, fmt.Errorf("gdelt %s: decode: %w", p.feed.ID, err)
	}
	limit := p.limit
	if limit <= 0 {
		limit = 100
	}
	out := make([]Candidate, 0, minInt(limit, len(payload.Articles)))
	for _, item := range payload.Articles {
		if len(out) >= limit {
			break
		}
		if strings.TrimSpace(item.URL) == "" || strings.TrimSpace(item.Title) == "" {
			continue
		}
		published := time.Time{}
		for _, layout := range []string{"20060102T150405Z", "20060102150405"} {
			if parsed, parseErr := time.Parse(layout, item.Seendate); parseErr == nil {
				published = parsed
				break
			}
		}
		out = append(out, Candidate{Title: strings.TrimSpace(item.Title), URL: strings.TrimSpace(item.URL), Publisher: item.Domain, Country: firstNonEmpty(p.feed.Country, item.SourceCountry), Language: firstNonEmpty(p.feed.Language, item.Language), Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, PublishedAt: published})
	}
	return out, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
