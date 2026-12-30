package dictionary

import (
	"strings"

	nethtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Definitions and examples arrive from MediaWiki's Parsoid-rendered HTML
// (real <a>/<span>/<link> elements, some carrying href/src attributes) and,
// defensively, from dictionaryapi.dev too even though that source is
// normally plain text already — third-party data is never trusted at face
// value.
//
// sanitizePlainText does not try to preserve any markup. It parses the
// fragment as HTML and keeps only text-node content, dropping every
// element (and, for script/style, their text content too) rather than
// escaping tags for display. That is a deliberate, stronger guarantee than
// an allowlist renderer: there is no tag left in the output for a
// mis-configured downstream consumer to reinterpret as markup, so there is
// no attribute/URL-scheme allowlist to keep correct over time either. If
// this ever needs to change to preserve inline formatting, treat that as
// the plan's "sanitization cannot remove active HTML safely" STOP
// condition until an allowlist renderer (see internal/services/news's
// sanitizeNode) is proven safe for this source too.
func sanitizePlainText(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// ParseFragment requires the context node's DataAtom to agree with its
	// Data (it validates DataAtom == atom.Lookup(Data) and errors out
	// otherwise, per x/net/html's ParseFragmentWithOptions) — leaving
	// DataAtom unset (its zero value) here made every call fail with
	// "inconsistent Node", which sanitizePlainText's fail-closed path then
	// turned into a silently empty result for every input, sanitized or
	// not. Setting it explicitly is what actually lets parsing succeed.
	context := &nethtml.Node{Type: nethtml.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := nethtml.ParseFragment(strings.NewReader(raw), context)
	if err != nil {
		// Fail closed: if the fragment can't be parsed safely, drop it
		// rather than risk passing anything through unsanitized.
		return ""
	}
	var b strings.Builder
	var walk func(*nethtml.Node)
	walk = func(n *nethtml.Node) {
		switch n.Type {
		case nethtml.TextNode:
			b.WriteString(n.Data)
		case nethtml.ElementNode:
			if n.Data == "script" || n.Data == "style" {
				return // drop the element AND its text content
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// sanitizeList sanitizes each item, drops empties, and caps the result at
// max entries — Sources and safety in the plan requires bounding result
// sizes, not just sanitizing individual fields.
func sanitizeList(raw []string, max int) []string {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		clean := sanitizePlainText(item)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
		if max > 0 && len(out) >= max {
			break
		}
	}
	return out
}
