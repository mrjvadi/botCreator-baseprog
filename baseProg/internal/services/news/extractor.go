package news

import (
	"bytes"
	"context"
	"errors"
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
func (e *Extractor) allowedByRobotsURL(ctx context.Context, raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return e.allowedByRobots(ctx, u)
}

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

func (e *Extractor) allowedByRobots(ctx context.Context, articleURL *url.URL) bool {
	origin := articleURL.Scheme + "://" + articleURL.Host
	e.mu.Lock()
	cached, ok := e.robots[origin]
	e.mu.Unlock()
	if ok && time.Since(cached.fetched) < 24*time.Hour {
		return cached.rules.Allowed(robotsPath(articleURL), e.userAgent)
	}
	robotsURL := origin + "/robots.txt"
	resp, err := e.http.Get(ctx, robotsURL, 512<<10)
	if err != nil {
		var statusErr httpStatusError
		if errors.As(err, &statusErr) && (statusErr.Status == 404 || statusErr.Status == 410) {
			rules := robotsRules{groups: make(map[string][]robotsRule)}
			e.cacheRobots(origin, rules)
			return true
		}
		return false
	}
	rules := parseRobots(string(resp.Body))
	e.cacheRobots(origin, rules)
	return rules.Allowed(robotsPath(articleURL), e.userAgent)
}

func (e *Extractor) cacheRobots(origin string, rules robotsRules) {
	e.mu.Lock()
	if len(e.robots) >= 256 {
		for key := range e.robots {
			delete(e.robots, key)
			break
		}
	}
	e.robots[origin] = robotsCacheEntry{fetched: time.Now(), rules: rules}
	e.mu.Unlock()
}

type robotsRule struct {
	allow bool
	path  string
}
type robotsRules struct{ groups map[string][]robotsRule }

func robotsPath(u *url.URL) string {
	p := u.EscapedPath()
	if p == "" {
		p = "/"
	}
	if u.RawQuery != "" {
		p += "?" + u.RawQuery
	}
	return p
}

func parseRobots(body string) robotsRules {
	r := robotsRules{groups: make(map[string][]robotsRule)}
	agents := []string{}
	seenRule := false
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.SplitN(line, "#", 2)[0])
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := strings.ToLower(strings.TrimSpace(parts[0])), strings.TrimSpace(parts[1])
		if key == "user-agent" {
			if seenRule {
				agents = nil
				seenRule = false
			}
			agents = append(agents, strings.ToLower(value))
			continue
		}
		if key != "allow" && key != "disallow" {
			continue
		}
		seenRule = true
		for _, agent := range agents {
			r.groups[agent] = append(r.groups[agent], robotsRule{allow: key == "allow", path: value})
		}
	}
	return r
}

func (r robotsRules) Allowed(path, userAgent string) bool {
	userAgent = strings.ToLower(userAgent)
	rules := r.groups["*"]
	bestAgentLength := 0
	for agent, candidateRules := range r.groups {
		if agent != "*" && strings.Contains(userAgent, agent) && len(agent) > bestAgentLength {
			bestAgentLength = len(agent)
			rules = candidateRules
		}
	}
	bestLength, allowed := -1, true
	for _, rule := range rules {
		if rule.path == "" {
			continue
		}
		if robotsPatternMatch(rule.path, path) && len(rule.path) > bestLength {
			bestLength, allowed = len(rule.path), rule.allow
		}
	}
	return allowed
}

func pageMetadata(root *nethtml.Node, base *url.URL) (canonical, imageURL, title string) {
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			attrs := attrMap(n)
			switch n.Data {
			case "link":
				if strings.EqualFold(attrs["rel"], "canonical") {
					canonical = resolveURL(base, attrs["href"])
				}
			case "meta":
				if strings.EqualFold(attrs["property"], "og:image") {
					imageURL = resolveURL(base, attrs["content"])
				}
				if strings.EqualFold(attrs["property"], "og:title") {
					title = attrs["content"]
				}
			case "title":
				if title == "" {
					title = nodeText(n)
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	return normalizeArticleURL(canonical), imageURL, strings.TrimSpace(title)
}

func findContentRoot(root *nethtml.Node) *nethtml.Node {
	var article, main, body *nethtml.Node
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		if n.Type == nethtml.ElementNode {
			switch n.Data {
			case "article":
				if article == nil {
					article = n
				}
			case "main":
				if main == nil {
					main = n
				}
			case "body":
				body = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(root)
	if article != nil {
		return article
	}
	if main != nil {
		return main
	}
	if body != nil {
		return body
	}
	return root
}

func nodeText(n *nethtml.Node) string {
	var b strings.Builder
	var walk func(*nethtml.Node)
	walk = func(x *nethtml.Node) {
		if x.Type == nethtml.TextNode {
			b.WriteString(x.Data)
			b.WriteByte(' ')
		}
		if x.Type == nethtml.ElementNode && (x.Data == "script" || x.Data == "style") {
			return
		}
		for c := x.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
func attrMap(n *nethtml.Node) map[string]string {
	out := make(map[string]string, len(n.Attr))
	for _, a := range n.Attr {
		out[strings.ToLower(a.Key)] = a.Val
	}
	return out
}
func resolveURL(base *url.URL, raw string) string {
	ref, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || raw == "" {
		return ""
	}
	return base.ResolveReference(ref).String()
}
func looksPaywalled(text string) bool {
	lower := strings.ToLower(text)
	for _, marker := range []string{"subscribe to continue", "sign in to continue", "subscription required", "برای ادامه مشترک شوید"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
func summarize(text string, max int) string {
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return strings.TrimSpace(string(runes[:max-3])) + "..."
}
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
func robotsPatternMatch(pattern, path string) bool {
	anchored := strings.HasSuffix(pattern, "$")
	pattern = strings.TrimSuffix(pattern, "$")
	// Classic glob DP over runes; patterns and paths are short.
	p, t := []rune(pattern), []rune(path)
	dp := make([][]bool, len(p)+1)
	for i := range dp {
		dp[i] = make([]bool, len(t)+1)
	}
	dp[0][0] = true
	for i := 1; i <= len(p); i++ {
		if p[i-1] == '*' {
			dp[i][0] = dp[i-1][0]
		}
	}
	for i := 1; i <= len(p); i++ {
		for j := 1; j <= len(t); j++ {
			if p[i-1] == '*' {
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			} else if p[i-1] == t[j-1] {
				dp[i][j] = dp[i-1][j-1]
			}
		}
	}
	if anchored {
		return dp[len(p)][len(t)]
	}
	for j := 0; j <= len(t); j++ {
		if dp[len(p)][j] {
			return true
		}
	}
	return false
}
