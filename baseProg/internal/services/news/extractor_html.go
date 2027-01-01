package news

import (
	"net/url"
	"strings"

	nethtml "golang.org/x/net/html"
)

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
