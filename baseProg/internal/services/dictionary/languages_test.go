package dictionary

import "testing"

func TestParseLanguageSetCustomSubsetDropsUnknownCodes(t *testing.T) {
	got := parseLanguageSet("en, fa,XX, ar ,")
	if len(got) != 3 {
		t.Fatalf("expected 3 known codes, got %v", got)
	}
	for _, code := range []string{"en", "fa", "ar"} {
		if _, ok := got[code]; !ok {
			t.Fatalf("missing %q in %v", code, got)
		}
	}
	if _, ok := got["xx"]; ok {
		t.Fatalf("unknown code should have been dropped: %v", got)
	}
}

func TestParseLanguageSetAllSelectsEverything(t *testing.T) {
	got := parseLanguageSet("all")
	if len(got) != len(languageRegistry) {
		t.Fatalf("expected %d languages, got %d", len(languageRegistry), len(got))
	}
	gotCaseInsensitive := parseLanguageSet("ALL")
	if len(gotCaseInsensitive) != len(languageRegistry) {
		t.Fatalf("expected case-insensitive 'all' to match")
	}
}

func TestParseLanguageSetEmptyYieldsEmptySet(t *testing.T) {
	got := parseLanguageSet("")
	if len(got) != 0 {
		t.Fatalf("expected empty set, got %v", got)
	}
}

func TestLanguageDisplayNameLookupCaseInsensitive(t *testing.T) {
	name, ok := languageDisplayName("EN")
	if !ok || name != "English" {
		t.Fatalf("name=%q ok=%v", name, ok)
	}
	if _, ok := languageDisplayName("zz"); ok {
		t.Fatal("expected unknown code to miss")
	}
}

func TestFilterLanguagesIntersectsWithAllowed(t *testing.T) {
	allowed := map[string]string{"en": "English", "fa": "Persian"}
	got := filterLanguages([]string{"en", "ar", "FA", "xx"}, allowed)
	if len(got) != 2 || got[0] != "en" || got[1] != "fa" {
		t.Fatalf("got=%v", got)
	}
}
