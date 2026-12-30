package dictionary

import (
	"strings"
	"testing"
	"time"
)

// --- normalizeWord ------------------------------------------------------

func TestNormalizeWordUnicodeNormalizesPersianArabic(t *testing.T) {
	// Persian "سلام" (hello) must round-trip through normalization intact.
	decomposed := "سلام"
	display, key, err := normalizeWord(decomposed)
	if err != nil {
		t.Fatalf("normalizeWord: %v", err)
	}
	if display == "" || key != strings.ToLower(display) {
		t.Fatalf("display=%q key=%q", display, key)
	}

	// A real combining-mark case: Arabic alef-with-hamza-above can be typed
	// as a single precomposed codepoint (U+0623) or as base alef (U+0627)
	// plus a combining hamza-above mark (U+0654). NFC must fold both to the
	// same normalized form so they compare equal.
	precomposed := "أ"      // ARABIC LETTER ALEF WITH HAMZA ABOVE
	decomposedHamza := "أ" // ARABIC LETTER ALEF + COMBINING HAMZA ABOVE
	if precomposed == decomposedHamza {
		t.Fatal("test fixture bug: precomposed and decomposed forms must differ as raw strings")
	}
	_, keyA, err := normalizeWord(precomposed)
	if err != nil {
		t.Fatal(err)
	}
	_, keyB, err := normalizeWord(decomposedHamza)
	if err != nil {
		t.Fatal(err)
	}
	if keyA != keyB {
		t.Fatalf("NFC forms diverged: %q vs %q", keyA, keyB)
	}
}

func TestNormalizeWordCasingProducesSameKeyDifferentDisplay(t *testing.T) {
	displayCat, keyCat, err := normalizeWord("Cat")
	if err != nil {
		t.Fatal(err)
	}
	displayLower, keyLower, err := normalizeWord("cat")
	if err != nil {
		t.Fatal(err)
	}
	if displayCat == displayLower {
		t.Fatalf("display should preserve case: %q vs %q", displayCat, displayLower)
	}
	if keyCat != keyLower {
		t.Fatalf("keys should be case-insensitive: %q vs %q", keyCat, keyLower)
	}
}

func TestNormalizeWordRejectsEmptyTooLongAndControlChars(t *testing.T) {
	cases := []string{"", "   ", strings.Repeat("a", maxWordRunes+1), "cat\x00", "cat\x1b[31m"}
	for _, raw := range cases {
		if _, _, err := normalizeWord(raw); err == nil {
			t.Fatalf("normalizeWord(%q): expected error, got none", raw)
		}
	}
}

func TestNormalizeWordAcceptsMaxLength(t *testing.T) {
	raw := strings.Repeat("a", maxWordRunes)
	if _, _, err := normalizeWord(raw); err != nil {
		t.Fatalf("normalizeWord at max length: %v", err)
	}
}

func TestNormalizeWordTrimsWhitespace(t *testing.T) {
	display, key, err := normalizeWord("  cat  ")
	if err != nil {
		t.Fatal(err)
	}
	if display != "cat" || key != "cat" {
		t.Fatalf("display=%q key=%q", display, key)
	}
}

// --- entryID --------------------------------------------------------------

func TestEntryIDDeterministicAndDistinguishesPOS(t *testing.T) {
	a := entryID("mediawiki", "en", "cat", "Noun")
	b := entryID("mediawiki", "en", "cat", "Noun")
	if a != b {
		t.Fatalf("entryID not deterministic: %q vs %q", a, b)
	}
	verb := entryID("mediawiki", "en", "cat", "Verb")
	if a == verb {
		t.Fatalf("different POS collided: %q", a)
	}
	// case/whitespace in POS should normalize to the same id
	c := entryID("mediawiki", "en", "cat", "  NOUN  ")
	if a != c {
		t.Fatalf("POS normalization mismatch: %q vs %q", a, c)
	}
}

func TestEntryIDEmptyPOSBecomesUnknown(t *testing.T) {
	id := entryID("dictionaryapi", "en", "cat", "")
	if !strings.HasSuffix(id, ":unknown") {
		t.Fatalf("expected :unknown suffix, got %q", id)
	}
}

func TestEntryIDDistinguishesSourceLanguageWord(t *testing.T) {
	base := entryID("mediawiki", "en", "cat", "noun")
	variants := []string{
		entryID("dictionaryapi", "en", "cat", "noun"),
		entryID("mediawiki", "fa", "cat", "noun"),
		entryID("mediawiki", "en", "dog", "noun"),
	}
	for _, v := range variants {
		if v == base {
			t.Fatalf("collision: %q", v)
		}
	}
}

// --- contentEqual / canonicalJSON -----------------------------------------

func TestContentEqualIgnoresBookkeepingFields(t *testing.T) {
	a := Entry{
		Word: "cat", Language: "en", PartOfSpeech: "noun",
		Definitions: []string{"a feline"}, Examples: []string{"the cat sat"},
		SourceRevision: "rev1", UpdatedAt: time.Now(),
	}
	b := a
	b.SourceRevision = "rev2"
	b.UpdatedAt = a.UpdatedAt.Add(24 * time.Hour)
	if !a.contentEqual(b) {
		t.Fatalf("expected content-equal despite revision/timestamp change")
	}
}

func TestContentEqualDetectsRealChanges(t *testing.T) {
	a := Entry{Word: "cat", Definitions: []string{"a feline"}}
	b := Entry{Word: "cat", Definitions: []string{"a feline mammal"}}
	if a.contentEqual(b) {
		t.Fatal("expected content change to be detected")
	}
}

func TestContentEqualIsOrderSensitive(t *testing.T) {
	// Per Entry's doc comment: canonical JSON re-marshals lists as-is, so
	// this is exact-order comparison — reordering counts as a change.
	a := Entry{Definitions: []string{"one", "two"}}
	b := Entry{Definitions: []string{"two", "one"}}
	if a.contentEqual(b) {
		t.Fatal("expected reordering to be treated as a content change")
	}
}
