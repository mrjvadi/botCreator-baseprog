package main

import "testing"

func TestParseEntry(t *testing.T) {
	symbol, url, ok := parseEntry("  gram:                      https://cdn.ir404.site/f/67c6f9/1781342173.svg")
	if !ok {
		t.Fatal("expected the line to parse")
	}
	if symbol != "gram" {
		t.Errorf("symbol = %q, want gram", symbol)
	}
	if url != "https://cdn.ir404.site/f/67c6f9/1781342173.svg" {
		t.Errorf("url = %q", url)
	}

	// Comments, blank lines and the file's top-level keys are not entries
	// — rewriting one of those would corrupt the file.
	for _, line := range []string{"", "# a comment", "icons:", "  # brent is drawn here", "  gram:"} {
		if _, _, ok := parseEntry(line); ok {
			t.Errorf("parseEntry(%q) matched, want no match", line)
		}
	}
}

func TestIDFromURL(t *testing.T) {
	id, ok := idFromURL("https://cdn.ir404.site/f/67c6f93091805448d40b7726db6856f3/1781342173.svg")
	if !ok || id != "67c6f93091805448d40b7726db6856f3" {
		t.Errorf("id = %q (ok=%v)", id, ok)
	}
	for _, url := range []string{"https://example.com/icon.svg", "https://cdn.ir404.site/f/", "https://cdn.ir404.site/f//x.svg"} {
		if _, ok := idFromURL(url); ok {
			t.Errorf("idFromURL(%q) succeeded, want a refusal rather than a wrong id", url)
		}
	}
}
