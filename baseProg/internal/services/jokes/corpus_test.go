package jokes

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCorpusFixture(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "fa.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCorpusProviderParsesPersianUnicodeAndDefaults(t *testing.T) {
	path := writeCorpusFixture(t, `{
		"language": "fa",
		"license": "CC0-1.0",
		"attribution": "test fixture",
		"jokes": [
			{"text": "چرا کامپیوتر سردش شد؟ چون پنجره‌هاش باز بود.", "category": "tech"},
			{"setup": "چرا ماهی مدرسه رو دوست نداشت؟", "delivery": "چون توی رودخانه‌شناسی می‌موند.", "category": "animals"},
			{"text": "بدون دسته‌بندی"}
		]
	}`)
	p := &corpusProvider{path: path}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 jokes, got %d: %+v", len(got), got)
	}
	for _, j := range got {
		if j.Language != "fa" || j.Source != "corpus" || j.License != "CC0-1.0" || !j.Safe {
			t.Fatalf("unexpected joke: %+v", j)
		}
		if !strings.Contains(j.Text, "چون") && j.Setup == "" {
			continue
		}
	}
	// The item without an explicit category defaults to "general".
	found := false
	for _, j := range got {
		if j.Category == "general" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing default category fallback: %+v", got)
	}
}

func TestCorpusProviderStableContentIDsAcrossRuns(t *testing.T) {
	path := writeCorpusFixture(t, `{"language":"fa","license":"CC0-1.0","jokes":[{"text":"یک جوک ثابت برای تست.","category":"general"}]}`)
	p := &corpusProvider{path: path}
	first, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for id := range first {
		if _, ok := second[id]; !ok {
			t.Fatalf("content ID not stable across fetches: %v vs %v", first, second)
		}
	}
}

func TestCorpusProviderRejectsMissingLicenseOrLanguage(t *testing.T) {
	path := writeCorpusFixture(t, `{"language":"fa","jokes":[{"text":"x"}]}`)
	if _, err := (&corpusProvider{path: path}).FetchAll(context.Background()); err == nil {
		t.Fatal("expected error for missing license")
	}
}

func TestCorpusProviderSkipsEmptyRecords(t *testing.T) {
	path := writeCorpusFixture(t, `{"language":"fa","license":"CC0-1.0","jokes":[{"category":"general"},{"setup":"only a setup, no delivery"}]}`)
	got, err := (&corpusProvider{path: path}).FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty/incomplete records to be skipped, got %+v", got)
	}
}

func TestCorpusProviderMissingFile(t *testing.T) {
	if _, err := (&corpusProvider{path: "/nonexistent/path/fa.json"}).FetchAll(context.Background()); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestRealCorpusFileIsValidAndSafe(t *testing.T) {
	// data/jokes/fa.json is the actual default corpus this service ships
	// with — verify it parses, every item is marked safe, and every
	// language/license field is populated (see plan 009's provenance
	// requirement).
	repoRoot, err := filepath.Abs(filepath.Join("..", "..", "..", "data", "jokes", "fa.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(repoRoot); statErr != nil {
		t.Skipf("data/jokes/fa.json not found at %s: %v", repoRoot, statErr)
	}
	got, err := (&corpusProvider{path: repoRoot}).FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected at least one joke in the default corpus")
	}
	for id, j := range got {
		if !j.Safe {
			t.Fatalf("default corpus must be all-safe, found unsafe joke %q", id)
		}
		if j.Language != "fa" || j.License == "" {
			t.Fatalf("joke %q missing language/license: %+v", id, j)
		}
	}
}
