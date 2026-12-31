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
	// Explicit per-feed grants from the catalog (NEWS-22). They only
	// take effect for publisher_policy / licensed_account_terms.
	AllowFullText bool
	AllowImage    bool
	Summary       string
	// ContentText/ImageURL are provider-supplied body/image, accepted
	// only for licensed_account_terms with the explicit grant. The
	// publisher page is never scraped to obtain them.
	ContentText string
	ImageURL    string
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
	// AllowFullText/AllowImage are the recorded explicit grant for
	// publisher_policy (written publisher policy) or
	// licensed_account_terms (account terms). Default false:
	// headline, short summary and link only (NEWS-22).
	AllowFullText bool `json:"allow_full_text,omitempty"`
	AllowImage    bool `json:"allow_image,omitempty"`
	Enabled       bool `json:"enabled"`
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
	if err := validateFeedCatalog(feeds); err != nil {
		return nil, err
	}
	return feeds, nil
}

// validateFeedCatalog rejects a malformed catalog at load instead of
// silently skipping feeds (D2-P2-20): duplicate/empty ids, unknown
// provider or license_mode, non-https feed URL on an enabled feed, and
// full-text/image grants on modes that can never carry them.
func validateFeedCatalog(feeds []FeedConfig) error {
	seen := make(map[string]bool, len(feeds))
	for _, f := range feeds {
		if strings.TrimSpace(f.ID) == "" || seen[f.ID] {
			return fmt.Errorf("news catalog: duplicate or empty feed id %q", f.ID)
		}
		seen[f.ID] = true
		switch strings.ToLower(f.Provider) {
		case "google", "rss", "gdelt", "guardian", "newsapi", "eventregistry":
		default:
			return fmt.Errorf("news catalog: feed %s: unknown provider %q", f.ID, f.Provider)
		}
		if !knownLicenseMode(f.LicenseMode) {
			return fmt.Errorf("news catalog: feed %s: unknown license_mode %q", f.ID, f.LicenseMode)
		}
		if (f.AllowFullText || f.AllowImage) && !fullTextAllowed(f.LicenseMode, true) {
			return fmt.Errorf("news catalog: feed %s: grant on license_mode %s is not permitted", f.ID, f.LicenseMode)
		}
		if f.Enabled {
			u, err := url.Parse(f.URL)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
				return fmt.Errorf("news catalog: feed %s: enabled feed URL must be https without credentials", f.ID)
			}
		}
	}
	return nil
}

func normalizeArticleURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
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
	normalized := validArticleURL(c.URL)
	title := plainText(c.Title, maxTitleRunes)
	if normalized == "" || title == "" {
		return Article{}, false
	}
	mode := normalizeLicenseMode(c.LicenseMode)
	a := Article{
		ID: articleID(normalized), Title: title, URL: normalized, DiscoveryURL: normalized,
		Source: c.Feed, Publisher: plainText(c.Publisher, maxPublisherRunes),
		Country: c.Country, Language: c.Language, Feed: c.Feed,
		Summary:     plainText(c.Summary, maxSummaryRunes),
		LicenseMode: mode, Attribution: plainText(c.Publisher, maxPublisherRunes),
		FullTextAllowed: c.AllowFullText, ImageAllowed: c.AllowImage,
		ExtractionStatus: ExtractionMetadataOnly,
		PublishedAt:      formatPublishedAt(c.PublishedAt), DiscoveredAt: time.Now().UTC(),
	}
	switch {
	case mode == LicensePublisherPolicy && fullTextAllowed(mode, c.AllowFullText):
		// Only a recorded publisher policy permits extraction, and
		// robots/paywall checks still apply inside Extract.
		if f.extractor != nil {
			a = f.extractor.Extract(ctx, a)
		}
	case mode == LicenseLicensedAccountTerms && fullTextAllowed(mode, c.AllowFullText):
		// Licensed terms are never bypassed by scraping the publisher
		// page: only body/image the provider API itself returned,
		// within the recorded grant, may be stored.
		if text := strings.TrimSpace(c.ContentText); text != "" {
			a.ContentText = text
			a.ExtractionStatus = ExtractionExtracted
			if a.Summary == "" {
				a.Summary = plainText(text, maxSummaryRunes)
			}
		}
		if imageAllowed(mode, c.AllowImage) {
			if img := validArticleURL(c.ImageURL); img != "" {
				a.Image.OriginalURL = img
			}
		}
	default:
		// discovery / metadata / unknown / no grant: headline, short
		// summary and link only. No extraction, no image (NEWS-22).
	}
	if f.media != nil && imageAllowed(a.LicenseMode, a.ImageAllowed) && a.ExtractionStatus == ExtractionExtracted && a.Image.OriginalURL != "" {
		if imgURL := validArticleURL(a.Image.OriginalURL); imgURL == "" {
			a.Image = MediaRef{}
		} else if f.extractor != nil && !f.extractor.allowedByRobotsURL(ctx, imgURL) {
			a.Image = MediaRef{}
		} else {
			ref, mediaErr := f.media.Save(ctx, imgURL)
			if mediaErr != nil {
				log.Printf("news: media skipped for article %s: %s", a.ID, boundedError(mediaErr))
				a.Image = MediaRef{}
			} else {
				a.Image = ref
			}
		}
	} else if !imageAllowed(a.LicenseMode, a.ImageAllowed) {
		a.Image = MediaRef{}
	}
	a = enforceLicense(a)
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
