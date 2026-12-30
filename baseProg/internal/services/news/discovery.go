package news

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

type Candidate struct {
	ExternalID  string
	Title       string
	URL         string
	Publisher   string
	Country     string
	Language    string
	Feed        string
	LicenseMode string
	Summary     string
	PublishedAt time.Time
}

type DiscoveryProvider interface {
	Name() string
	Discover(context.Context) ([]Candidate, error)
}

type FeedConfig struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	URL         string `json:"url"`
	Country     string `json:"country"`
	Language    string `json:"language"`
	LicenseMode string `json:"license_mode"`
	Enabled     bool   `json:"enabled"`
}

func loadFeedCatalog(path string) ([]FeedConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("news catalog: %w", err)
	}
	var feeds []FeedConfig
	if err := json.Unmarshal(b, &feeds); err != nil {
		return nil, fmt.Errorf("news catalog: decode: %w", err)
	}
	return feeds, nil
}

func normalizeArticleURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" {
		return strings.TrimSpace(raw)
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") || lower == "gclid" || lower == "fbclid" {
			q.Del(key)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func articleID(rawURL string) string {
	sum := sha256.Sum256([]byte(normalizeArticleURL(rawURL)))
	return hex.EncodeToString(sum[:])
}

type catalogFetcher struct {
	providers   []DiscoveryProvider
	extractor   *Extractor
	media       *mediaStore
	concurrency int
}

func (f *catalogFetcher) Name() string { return "global-news" }

func (f *catalogFetcher) FetchAll(ctx context.Context) (map[string]Article, error) {
	candidates := make([]Candidate, 0)
	var providerErrors []string
	for _, provider := range f.providers {
		found, err := provider.Discover(ctx)
		if err != nil {
			providerErrors = append(providerErrors, provider.Name()+": "+err.Error())
			continue
		}
		candidates = append(candidates, found...)
	}
	if len(candidates) == 0 && len(providerErrors) > 0 {
		return nil, fmt.Errorf("news discovery: %s", strings.Join(providerErrors, "; "))
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].PublishedAt.After(candidates[j].PublishedAt) })
	out := make(map[string]Article, len(candidates))
	concurrency := f.concurrency
	if concurrency <= 0 {
		concurrency = 8
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var outMu sync.Mutex
	for _, c := range candidates {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(c Candidate) {
			defer wg.Done()
			defer func() { <-sem }()
			a, ok := f.processCandidate(ctx, c)
			if !ok {
				return
			}
			outMu.Lock()
			if previous, exists := out[a.ID]; !exists || previous.ExtractionStatus != ExtractionExtracted {
				out[a.ID] = a
			}
			outMu.Unlock()
		}(c)
	}
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return out, nil
}

func (f *catalogFetcher) processCandidate(ctx context.Context, c Candidate) (Article, bool) {
	normalized := normalizeArticleURL(c.URL)
	if normalized == "" || c.Title == "" {
		return Article{}, false
	}
	a := Article{ID: articleID(normalized), Title: c.Title, URL: normalized, DiscoveryURL: normalized, Source: c.Feed, Publisher: c.Publisher, Country: c.Country, Language: c.Language, Feed: c.Feed, Summary: c.Summary, ExtractionStatus: ExtractionMetadataOnly, PublishedAt: formatPublishedAt(c.PublishedAt), DiscoveredAt: time.Now().UTC()}
	if f.extractor != nil {
		a = f.extractor.Extract(ctx, a)
	}
	if f.media != nil && a.ExtractionStatus == ExtractionExtracted && a.Image.OriginalURL != "" {
		ref, mediaErr := f.media.Save(ctx, a.Image.OriginalURL)
		if mediaErr != nil {
			log.Printf("news: media skipped for article %s: %s", a.ID, boundedError(mediaErr))
			a.Image = MediaRef{}
		} else {
			a.Image = ref
		}
	}
	identity := a.CanonicalURL
	if identity == "" {
		identity = a.URL
	}
	a.ID = articleID(identity)
	return a, true
}

func formatPublishedAt(t time.Time) string {
	if t.IsZero() {
		t = time.Now().UTC()
	}
	return t.UTC().Format("2006-01-02 15:04:05")
}
