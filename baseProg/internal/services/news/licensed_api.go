package news

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

type licensedProvider struct {
	feed   FeedConfig
	http   *safeHTTPClient
	apiKey string
	kind   string
	limit  int
}

func (p *licensedProvider) Name() string { return p.feed.ID }

func (p *licensedProvider) Discover(ctx context.Context) ([]Candidate, error) {
	switch p.kind {
	case "guardian":
		return p.discoverGuardian(ctx)
	case "newsapi":
		return p.discoverNewsAPI(ctx)
	case "eventregistry":
		return p.discoverEventRegistry(ctx)
	default:
		return nil, fmt.Errorf("licensed provider %s: unsupported kind", p.feed.ID)
	}
}

func (p *licensedProvider) discoverGuardian(ctx context.Context) ([]Candidate, error) {
	raw, err := withAPIKey(p.feed.URL, "api-key", p.apiKey)
	if err != nil {
		return nil, err
	}
	resp, err := p.http.Get(ctx, raw, maxDocumentBytes)
	if err != nil {
		return nil, fmt.Errorf("guardian %s: %s", p.feed.ID, p.redact(err))
	}
	var payload struct {
		Response struct {
			Results []struct{ ID, WebTitle, WebURL, WebPublicationDate string } `json:"results"`
		} `json:"response"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, minInt(p.maxItems(), len(payload.Response.Results)))
	for _, item := range payload.Response.Results {
		if len(out) >= p.maxItems() {
			break
		}
		out = append(out, Candidate{ExternalID: item.ID, Title: item.WebTitle, URL: item.WebURL, Publisher: "The Guardian", Country: p.feed.Country, Language: p.feed.Language, Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, PublishedAt: parseFeedTime(item.WebPublicationDate)})
	}
	return out, nil
}

func (p *licensedProvider) discoverNewsAPI(ctx context.Context) ([]Candidate, error) {
	raw, err := withAPIKey(p.feed.URL, "apiKey", p.apiKey)
	if err != nil {
		return nil, err
	}
	resp, err := p.http.Get(ctx, raw, maxDocumentBytes)
	if err != nil {
		return nil, fmt.Errorf("newsapi %s: %s", p.feed.ID, p.redact(err))
	}
	var payload struct {
		Articles []struct {
			Source struct {
				Name string `json:"name"`
			} `json:"source"`
			Title, URL, Description, PublishedAt string
		} `json:"articles"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, minInt(p.maxItems(), len(payload.Articles)))
	for _, item := range payload.Articles {
		if len(out) >= p.maxItems() {
			break
		}
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		out = append(out, Candidate{Title: item.Title, URL: item.URL, Publisher: item.Source.Name, Country: p.feed.Country, Language: p.feed.Language, Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, Summary: item.Description, PublishedAt: parseFeedTime(item.PublishedAt)})
	}
	return out, nil
}

func (p *licensedProvider) discoverEventRegistry(ctx context.Context) ([]Candidate, error) {
	raw, err := withAPIKey(p.feed.URL, "apiKey", p.apiKey)
	if err != nil {
		return nil, err
	}
	resp, err := p.http.Get(ctx, raw, maxDocumentBytes)
	if err != nil {
		return nil, fmt.Errorf("event registry %s: %s", p.feed.ID, p.redact(err))
	}
	var payload struct {
		Articles struct {
			Results []struct {
				URI, URL, Title, DateTime, Lang string
				Source                          struct {
					Title string `json:"title"`
				} `json:"source"`
			} `json:"results"`
		} `json:"articles"`
	}
	if err := json.Unmarshal(resp.Body, &payload); err != nil {
		return nil, err
	}
	out := make([]Candidate, 0, minInt(p.maxItems(), len(payload.Articles.Results)))
	for _, item := range payload.Articles.Results {
		if len(out) >= p.maxItems() {
			break
		}
		if strings.TrimSpace(item.URL) == "" {
			continue
		}
		out = append(out, Candidate{ExternalID: item.URI, Title: item.Title, URL: item.URL, Publisher: item.Source.Title, Country: p.feed.Country, Language: firstNonEmpty(p.feed.Language, item.Lang), Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, PublishedAt: parseFeedTime(item.DateTime)})
	}
	return out, nil
}

func (p *licensedProvider) maxItems() int {
	if p.limit > 0 {
		return p.limit
	}
	return 100
}

func withAPIKey(raw, parameter, key string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		// Never echo the raw URL: it may carry credentials (D2-P2-21).
		return "", fmt.Errorf("licensed provider: feed URL must be https without credentials")
	}
	q := u.Query()
	q.Set(parameter, key)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// redact strips the provider API key from any error text before it
// can reach a log or caller (D2-P2-21).
func (p *licensedProvider) redact(err error) string {
	s := err.Error()
	if p.apiKey != "" {
		s = strings.ReplaceAll(s, p.apiKey, "[redacted]")
	}
	return boundedError(fmt.Errorf("%s", s))
}
