package news

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

type rssProvider struct {
	feed  FeedConfig
	http  *safeHTTPClient
	limit int
}

func (p *rssProvider) Name() string { return p.feed.ID }

type rssItem struct {
	GUID        string `xml:"guid"`
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	Date        string `xml:"date"`
	Source      string `xml:"source"`
}

type xmlFeed struct {
	Channel struct {
		Title string    `xml:"title"`
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
	Title   string    `xml:"title"`
	Items   []rssItem `xml:"item"`
	Entries []struct {
		ID        string `xml:"id"`
		Title     string `xml:"title"`
		Summary   string `xml:"summary"`
		Content   string `xml:"content"`
		Updated   string `xml:"updated"`
		Published string `xml:"published"`
		Links     []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
		Source struct {
			Title string `xml:"title"`
		} `xml:"source"`
	} `xml:"entry"`
}

func (p *rssProvider) Discover(ctx context.Context) ([]Candidate, error) {
	resp, err := p.http.Get(ctx, p.feed.URL, maxDocumentBytes)
	if err != nil {
		return nil, fmt.Errorf("rss %s: %w", p.feed.ID, err)
	}
	var doc xmlFeed
	if err := xml.Unmarshal(resp.Body, &doc); err != nil {
		return nil, fmt.Errorf("rss %s: decode: %w", p.feed.ID, err)
	}
	maxItems := p.limit
	if maxItems <= 0 {
		maxItems = 100
	}
	out := make([]Candidate, 0, maxItems)
	feedTitle := firstNonEmpty(doc.Channel.Title, doc.Title, p.feed.ID)
	items := append(doc.Channel.Items, doc.Items...)
	for _, item := range items {
		if len(out) >= maxItems {
			break
		}
		if strings.TrimSpace(item.Title) == "" || strings.TrimSpace(item.Link) == "" {
			continue
		}
		out = append(out, Candidate{ExternalID: item.GUID, Title: strings.TrimSpace(item.Title), URL: strings.TrimSpace(item.Link), Publisher: firstNonEmpty(strings.TrimSpace(item.Source), feedTitle), Country: p.feed.Country, Language: p.feed.Language, Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, Summary: stripMarkup(item.Description), PublishedAt: parseFeedTime(firstNonEmpty(item.PubDate, item.Date))})
	}
	for _, entry := range doc.Entries {
		if len(out) >= maxItems {
			break
		}
		link := ""
		for _, candidate := range entry.Links {
			if candidate.Rel == "" || candidate.Rel == "alternate" {
				link = candidate.Href
				break
			}
		}
		if strings.TrimSpace(entry.Title) == "" || strings.TrimSpace(link) == "" {
			continue
		}
		out = append(out, Candidate{ExternalID: entry.ID, Title: strings.TrimSpace(entry.Title), URL: strings.TrimSpace(link), Publisher: firstNonEmpty(entry.Source.Title, feedTitle), Country: p.feed.Country, Language: p.feed.Language, Feed: p.feed.ID, LicenseMode: p.feed.LicenseMode, AllowFullText: p.feed.AllowFullText, AllowImage: p.feed.AllowImage, Summary: stripMarkup(firstNonEmpty(entry.Summary, entry.Content)), PublishedAt: parseFeedTime(firstNonEmpty(entry.Published, entry.Updated))})
	}
	return out, nil
}

func parseFeedTime(raw string) time.Time {
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano, time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, "Mon, 02 Jan 2006 15:04:05 MST"} {
		if parsed, err := time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func stripMarkup(s string) string {
	var out strings.Builder
	inTag := false
	for _, r := range s {
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' {
			inTag = false
			out.WriteByte(' ')
			continue
		}
		if !inTag {
			out.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(out.String()), " ")
}
