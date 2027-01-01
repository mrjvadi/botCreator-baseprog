package dictionary

import (
	"net/url"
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

// validProviderURL accepts only https URLs on the known dictionary
// source hosts (Wiktionary/Wikimedia and dictionaryapi.dev), with no
// embedded credentials. Pronunciation audio and source URLs from a
// provider response are stored and served only if they pass; anything
// else (javascript:, data:, attacker host) is dropped (D2-P1-10).
func validProviderURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n<>\"'") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case host == "api.dictionaryapi.dev",
		host == "upload.wikimedia.org",
		strings.HasSuffix(host, ".wiktionary.org"),
		strings.HasSuffix(host, ".wikimedia.org"):
		return raw
	}
	return ""
}

// validProviderBaseURL is the startup check for configured provider
// bases: https only on a known dictionary host (mediawiki:
// *.wiktionary.org, dictionaryapi: api.dictionaryapi.dev), http only
// on loopback for a local fixture. An unknown https host disables
// the provider, so words never go to an unknown destination.
// validProviderBaseURLFor validates one provider against its own
// known host only: mediawiki never accepts api.dictionaryapi.dev and
// dictionaryapi never accepts *.wiktionary.org.
func validProviderBaseURLFor(provider, raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" {
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	if u.Scheme != "https" {
		return false
	}
	switch provider {
	case "mediawiki":
		return strings.HasSuffix(host, ".wiktionary.org")
	case "dictionaryapi":
		return host == "api.dictionaryapi.dev"
	}
	return false
}

func validProviderBaseURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" {
		switch host {
		case "localhost", "127.0.0.1", "::1":
			return true
		}
		return false
	}
	if u.Scheme != "https" {
		return false
	}
	return host == "api.dictionaryapi.dev" || strings.HasSuffix(host, ".wiktionary.org")
}

// sanitizeEntry re-validates a stored/cached entry on every read:
// plain text only, pronunciation/source URLs only https on known
// hosts, bounded lists. Legacy documents cannot leak markup or an
// attacker URL (DICTIONARY-06).
func sanitizeEntry(e Entry) Entry {
	e.Word = sanitizePlainText(e.Word)
	e.Definitions = sanitizeList(e.Definitions, maxDefs)
	e.Examples = sanitizeList(e.Examples, maxExamples)
	e.Related = sanitizeList(e.Related, maxRelated)
	e.SourceURL = validProviderURL(e.SourceURL)
	// Attribution is re-sanitized on every read: a legacy document
	// carrying a foreign URL in attribution never serves it raw.
	e.Attribution = sanitizeAttribution(e.Attribution)
	prons := make([]Pronunciation, 0, len(e.Pronunciations))
	for _, pr := range e.Pronunciations {
		text, audio := sanitizePlainText(pr.Text), validProviderURL(pr.Audio)
		if text == "" && audio == "" {
			continue
		}
		prons = append(prons, Pronunciation{Text: text, Audio: audio})
		if len(prons) >= maxPron {
			break
		}
	}
	e.Pronunciations = prons
	return e
}

// sanitizeAttribution keeps attribution as plain text and drops any
// URL-like token that is not https on a known dictionary host,
// including scheme-relative //host/path and javascript:/data:
// forms without :// (DICTIONARY-06 round-2 amendment).
func sanitizeAttribution(raw string) string {
	clean := sanitizePlainText(raw)
	fields := strings.Fields(clean)
	for i, f := range fields {
		trimmed := strings.Trim(f, "(),.;<>\"'[]{}")
		if urlLikeToken(trimmed) && validProviderURL(trimmed) == "" {
			fields[i] = strings.Replace(f, trimmed, "", 1)
		}
	}
	return strings.Join(strings.Fields(strings.Join(fields, " ")), " ")
}

func urlLikeToken(s string) bool {
	if strings.Contains(s, "://") || strings.HasPrefix(s, "//") {
		return true
	}
	// scheme: form (javascript:alert(1), data:text/html, http:...)
	colon := strings.Index(s, ":")
	if colon <= 0 {
		return false
	}
	for i, r := range s[:colon] {
		ok := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' ||
			i > 0 && (r >= '0' && r <= '9' || r == '+' || r == '-' || r == '.')
		if !ok {
			return false
		}
	}
	return true
}
