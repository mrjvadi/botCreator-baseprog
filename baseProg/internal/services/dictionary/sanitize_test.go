package dictionary

import (
	"strings"
	"testing"
)

// These are exactly the plan's STOP-condition risk area: "Sanitization
// cannot remove active HTML safely." Each case proves active content
// (a script tag, an event-handler attribute, a javascript: URL) never
// survives sanitizePlainText — not escaped-for-display, but structurally
// gone, since the function keeps only text-node content.

func TestSanitizePlainTextStripsScriptTagAndItsContent(t *testing.T) {
	in := `<script>alert(document.cookie)</script>hello`
	got := sanitizePlainText(in)
	if got != "hello" {
		t.Fatalf("script content leaked: %q", got)
	}
}

func TestSanitizePlainTextStripsOnErrorAttributePayload(t *testing.T) {
	in := `<img src=x onerror=alert(1)>cat`
	got := sanitizePlainText(in)
	if got != "cat" {
		t.Fatalf("expected only text content, got %q", got)
	}
	if containsAny(got, "onerror", "alert", "<img", "src=") {
		t.Fatalf("attribute payload leaked into output: %q", got)
	}
}

func TestSanitizePlainTextStripsJavascriptURLAnchorKeepsText(t *testing.T) {
	in := `<a href="javascript:alert(1)">click me</a>`
	got := sanitizePlainText(in)
	if got != "click me" {
		t.Fatalf("got=%q", got)
	}
	if containsAny(got, "javascript:", "href", "<a") {
		t.Fatalf("anchor markup/URL leaked: %q", got)
	}
}

func TestSanitizePlainTextStripsStyleTagAndItsContent(t *testing.T) {
	in := `<style>body{background:url(javascript:alert(1))}</style>word`
	got := sanitizePlainText(in)
	if got != "word" {
		t.Fatalf("style content leaked: %q", got)
	}
}

func TestSanitizePlainTextHandlesNestedAndUnclosedTags(t *testing.T) {
	cases := []string{
		`<div><span><script>evil()</script>safe</span></div>`,
		`<script>evil() // unterminated`,
		`<svg onload=alert(1)>text</svg>`,
		`<iframe src="javascript:alert(1)"></iframe>trailing`,
	}
	for _, in := range cases {
		got := sanitizePlainText(in)
		if containsAny(got, "<script", "<svg", "<iframe", "onload", "javascript:", "evil(") {
			t.Fatalf("active content leaked for input %q: got %q", in, got)
		}
	}
}

func TestSanitizePlainTextPreservesLegitimateWikitextContent(t *testing.T) {
	in := `<span class="usage-label-sense"></span> A <a href="/wiki/mammal">mammal</a> of the family <a href="/wiki/Felidae">Felidae</a>.`
	got := sanitizePlainText(in)
	// Exact whitespace around punctuation isn't the point; the real
	// (non-markup) content must survive even though every tag is gone.
	if !strings.Contains(got, "mammal") || !strings.Contains(got, "Felidae") {
		t.Fatalf("legitimate content lost: %q", got)
	}
	if containsAny(got, "<a", "<span", "href=") {
		t.Fatalf("markup leaked: %q", got)
	}
}

func TestSanitizePlainTextCollapsesWhitespaceAndTrims(t *testing.T) {
	got := sanitizePlainText("  hello   \n\t  world  ")
	if got != "hello world" {
		t.Fatalf("got=%q", got)
	}
}

func TestSanitizePlainTextEmptyAndPlainText(t *testing.T) {
	if got := sanitizePlainText(""); got != "" {
		t.Fatalf("empty input: got=%q", got)
	}
	if got := sanitizePlainText("   "); got != "" {
		t.Fatalf("whitespace-only input: got=%q", got)
	}
	if got := sanitizePlainText("plain text, no markup"); got != "plain text, no markup" {
		t.Fatalf("plain text altered: got=%q", got)
	}
}

// --- sanitizeList -----------------------------------------------------

func TestSanitizeListDropsEmptiesDedupesAndCaps(t *testing.T) {
	in := []string{"a definition", "<script>bad()</script>", "a definition", "", "   ", "another"}
	got := sanitizeList(in, 2)
	if len(got) != 2 {
		t.Fatalf("expected cap of 2, got %v", got)
	}
	if got[0] != "a definition" || got[1] != "another" {
		t.Fatalf("unexpected content: %v", got)
	}
}

func TestSanitizeListNoLimitWhenMaxIsZero(t *testing.T) {
	in := []string{"one", "two", "three"}
	got := sanitizeList(in, 0)
	if len(got) != 3 {
		t.Fatalf("expected no cap, got %v", got)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestValidProviderURL(t *testing.T) {
	for _, raw := range []string{
		"javascript:alert(1)", "data:audio/mp3;base64,x",
		"http://upload.wikimedia.org/a.mp3",
		"https://evil.example/a.mp3",
		"https://user:pass@upload.wikimedia.org/a.mp3",
	} {
		if got := validProviderURL(raw); got != "" {
			t.Fatalf("unsafe provider URL accepted: %s -> %s", raw, got)
		}
	}
	for _, raw := range []string{
		"https://upload.wikimedia.org/a.mp3",
		"https://en.wiktionary.org/wiki/cat",
		"https://api.dictionaryapi.dev/media/pronunciations/en/cat.mp3",
	} {
		if got := validProviderURL(raw); got != raw {
			t.Fatalf("valid provider URL rejected: %s", raw)
		}
	}
	if validProviderBaseURL("http://dict.example.com") {
		t.Fatal("plain http dictionary base accepted")
	}
}
