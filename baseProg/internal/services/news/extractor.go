package news

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	stdhtml "html"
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
	if canonical != "" {
		article.CanonicalURL = canonical
	} else {
		article.CanonicalURL = normalizeArticleURL(resp.FinalURL.String())
	}
	if article.Title == "" && pageTitle != "" {
		article.Title = pageTitle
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
	article.ContentHTML = sanitizeNode(root, resp.FinalURL)
	if imageURL != "" {
		article.Image.OriginalURL = imageURL
	}
	if article.Summary == "" {
		article.Summary = summarize(plain, 320)
	}
	article.ExtractionStatus = ExtractionExtracted
	return article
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
		return cached.rules.Allowed(articleURL.EscapedPath(), e.userAgent)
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
	return rules.Allowed(articleURL.EscapedPath(), e.userAgent)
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
		if strings.HasPrefix(path, rule.path) && len(rule.path) > bestLength {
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

var allowedArticleTags = map[string]bool{"article": true, "section": true, "div": true, "p": true, "h1": true, "h2": true, "h3": true, "h4": true, "ul": true, "ol": true, "li": true, "blockquote": true, "pre": true, "code": true, "strong": true, "b": true, "em": true, "i": true, "a": true, "br": true, "figure": true, "figcaption": true, "img": true}

func sanitizeNode(root *nethtml.Node, base *url.URL) string {
	var b strings.Builder
	for c := root.FirstChild; c != nil; c = c.NextSibling {
		renderSafe(&b, c, base)
	}
	return strings.TrimSpace(b.String())
}

func renderSafe(b *strings.Builder, n *nethtml.Node, base *url.URL) {
	if n.Type == nethtml.TextNode {
		b.WriteString(stdhtml.EscapeString(n.Data))
		return
	}
	if n.Type != nethtml.ElementNode {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderSafe(b, c, base)
		}
		return
	}
	if n.Data == "script" || n.Data == "style" || n.Data == "form" || n.Data == "iframe" || n.Data == "object" || n.Data == "embed" {
		return
	}
	allowed := allowedArticleTags[n.Data]
	if allowed {
		b.WriteByte('<')
		b.WriteString(n.Data)
		attrs := attrMap(n)
		if n.Data == "a" {
			if href := safeResolvedURL(base, attrs["href"]); href != "" {
				fmt.Fprintf(b, ` href="%s" rel="nofollow noopener"`, stdhtml.EscapeString(href))
			}
		}
		if n.Data == "img" {
			if src := safeResolvedURL(base, attrs["src"]); src != "" {
				fmt.Fprintf(b, ` src="%s"`, stdhtml.EscapeString(src))
			}
			if alt := attrs["alt"]; alt != "" {
				fmt.Fprintf(b, ` alt="%s"`, stdhtml.EscapeString(alt))
			}
		}
		b.WriteByte('>')
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		renderSafe(b, c, base)
	}
	if allowed && n.Data != "br" && n.Data != "img" {
		b.WriteString("</")
		b.WriteString(n.Data)
		b.WriteByte('>')
	}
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
func safeResolvedURL(base *url.URL, raw string) string {
	resolved := resolveURL(base, raw)
	u, err := url.Parse(resolved)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	return resolved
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
	return strings.TrimSpace(string(runes[:max])) + "..."
}
func boundedError(err error) string {
	s := err.Error()
	if len(s) > 300 {
		return s[:300]
	}
	return s
}
