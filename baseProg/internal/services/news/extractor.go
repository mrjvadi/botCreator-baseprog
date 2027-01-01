package news

import (
	"bytes"
	"context"
	"net/url"
	"strings"
	"sync"
	"time"

	nethtml "golang.org/x/net/html"
)

const ExtractionPaywalled = "paywalled"

type robotsCacheEntry struct {
	fetched time.Time
	rules   robotsRules
	failed  bool // negative cache: fetch error, short TTL (D2-P2-19)
}

type Extractor struct {
	http      *safeHTTPClient
	userAgent string
	hostDelay time.Duration
	mu        sync.Mutex
	robots    map[string]robotsCacheEntry
	lastHost  map[string]time.Time
	hostSlots map[string]chan struct{}
}

func newExtractor(client *safeHTTPClient, userAgent string, hostDelay time.Duration) *Extractor {
	if hostDelay < 0 {
		hostDelay = 0
	}
	return &Extractor{http: client, userAgent: userAgent, hostDelay: hostDelay, robots: make(map[string]robotsCacheEntry), lastHost: make(map[string]time.Time), hostSlots: make(map[string]chan struct{})}
}

func (e *Extractor) Extract(ctx context.Context, article Article) Article {
	// Defense in depth (NEWS-22): extraction is only for a recorded
	// publisher policy with the explicit grant. Licensed providers are
	// never scraped; discovery/metadata never extract.
	if normalizeLicenseMode(article.LicenseMode) != LicensePublisherPolicy || !fullTextAllowed(article.LicenseMode, article.FullTextAllowed) {
		article.ExtractionStatus = ExtractionMetadataOnly
		article.ContentText, article.ContentHTML = "", ""
		return article
	}
	u, err := url.Parse(article.URL)
	if err != nil || u.Hostname() == "" {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = "invalid article URL"
		return article
	}
	resolved, err := e.http.Resolve(ctx, u.String())
	if err != nil {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = boundedError(err)
		return article
	}
	u = resolved
	article.URL = normalizeArticleURL(u.String())
	release, err := e.acquireHost(ctx, u.Hostname())
	if err != nil {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = boundedError(err)
		return article
	}
	defer release()
	if !e.allowedByRobots(ctx, u) {
		article.ExtractionStatus = ExtractionRobotsDenied
		return article
	}
	if err := e.waitForHost(ctx, u.Hostname()); err != nil {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = err.Error()
		return article
	}
	resp, err := e.http.Get(ctx, u.String(), maxDocumentBytes)
	article.FetchedAt = time.Now().UTC()
	if err != nil {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = boundedError(err)
		return article
	}
	// The GET may have redirected again past Resolve: robots and host
	// politeness are re-checked on the final URL before any content is
	// kept (D2-P1-03).
	if resp.FinalURL != nil && resp.FinalURL.String() != u.String() {
		if !e.allowedByRobots(ctx, resp.FinalURL) {
			article.ExtractionStatus = ExtractionRobotsDenied
			article.ContentText, article.ContentHTML = "", ""
			return article
		}
		u = resp.FinalURL
		article.URL = normalizeArticleURL(u.String())
	}
	if !strings.Contains(resp.ContentType, "text/html") && !strings.Contains(resp.ContentType, "application/xhtml+xml") {
		article.ExtractionStatus = ExtractionUnsupported
		return article
	}
	doc, err := nethtml.Parse(bytes.NewReader(resp.Body))
	if err != nil {
		article.ExtractionStatus = ExtractionFailed
		article.ExtractionError = boundedError(err)
		return article
	}
	canonical, imageURL, pageTitle := pageMetadata(doc, resp.FinalURL)
	// A canonical is identity only on the same host as the final URL
	// (www variant allowed); a foreign or dangerous canonical is
	// ignored, never stored (D2-P1-01).
	if canonical != "" && sameHost(canonical, resp.FinalURL.String()) {
		article.CanonicalURL = canonical
	} else {
		article.CanonicalURL = normalizeArticleURL(resp.FinalURL.String())
	}
	if article.Title == "" && pageTitle != "" {
		article.Title = plainText(pageTitle, maxTitleRunes)
	}
	root := findContentRoot(doc)
	plain := nodeText(root)
	if looksPaywalled(plain) {
		article.ExtractionStatus = ExtractionPaywalled
		return article
	}
	if len(strings.Fields(plain)) < 20 {
		article.ExtractionStatus = ExtractionUnsupported
		return article
	}
	article.ContentText = plain
	// ContentHTML is derived on read from ContentText; storing both
	// copies is the dual-text waste removed in D2-P2-17. Inline images
	// are not hotlinked from the publisher either (NEWS-22).
	article.ContentHTML = ""
	if imageAllowed(article.LicenseMode, article.ImageAllowed) {
		if img := validArticleURL(imageURL); img != "" {
			article.Image.OriginalURL = img
		}
	}
	if article.Summary == "" {
		article.Summary = summarize(plain, maxSummaryRunes)
	}
	article.ExtractionStatus = ExtractionExtracted
	return article
}

// allowedByRobotsURL checks robots for an absolute URL (image host
// included); an unparseable or non-http(s) URL is denied.

func sameHost(a, b string) bool {
	ua, errA := url.Parse(a)
	ub, errB := url.Parse(b)
	if errA != nil || errB != nil {
		return false
	}
	ha := strings.TrimPrefix(strings.ToLower(ua.Hostname()), "www.")
	hb := strings.TrimPrefix(strings.ToLower(ub.Hostname()), "www.")
	return ha != "" && ha == hb
}

func (e *Extractor) acquireHost(ctx context.Context, host string) (func(), error) {
	e.mu.Lock()
	slot := e.hostSlots[host]
	if slot == nil {
		slot = make(chan struct{}, 1)
		e.hostSlots[host] = slot
	}
	e.mu.Unlock()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (e *Extractor) waitForHost(ctx context.Context, host string) error {
	e.mu.Lock()
	wait := e.hostDelay - time.Since(e.lastHost[host])
	e.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	e.mu.Lock()
	e.lastHost[host] = time.Now()
	e.mu.Unlock()
	return nil
}

type robotsRules struct{ groups map[string][]robotsRule }

func boundedError(err error) string {
	s := err.Error()
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

// robotsPatternMatch implements the robots.txt pattern language: "*"
// matches any sequence and a trailing "$" anchors the end; without "$"
// the pattern is a prefix pattern (D2-P1-03).
