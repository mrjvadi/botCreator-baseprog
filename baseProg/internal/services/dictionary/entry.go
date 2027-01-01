package dictionary

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const (
	maxWordRunes  = 64
	maxDefs       = 20
	maxExamples   = 10
	maxRelated    = 20
	maxPron       = 10
	maxSearchHits = 50
)

type Pronunciation struct {
	Text  string `json:"text,omitempty" bson:"text,omitempty"`
	Audio string `json:"audio,omitempty" bson:"audio,omitempty"`
}

// Entry is one word/language/part-of-speech sense group from one source.
// A single (word, language, source) lookup commonly yields several Entry
// values — one per part of speech — which is why PartOfSpeech is part of
// the identity (see entryID) rather than a list living inside one document.
//
// Definitions/Examples/Related/Pronunciations are compared for the
// UpsertAll change-detection via canonicalContent's JSON encoding rather
// than Go's == (slices make Entry non-comparable directly, and the plan
// calls for canonical JSON/hash comparison of the list fields specifically
// so that reordering-only "changes" from a source don't get treated the
// same as a real content edit — canonical JSON here re-marshals the slices
// as they are, so this is exact-order comparison, matching how the
// providers already emit these lists in a stable, source-defined order).
type Entry struct {
	ID             string          `json:"id" bson:"_id"`
	Word           string          `json:"word" bson:"word"`
	WordKey        string          `json:"-" bson:"word_key"`
	Language       string          `json:"language" bson:"language"`
	PartOfSpeech   string          `json:"part_of_speech,omitempty" bson:"part_of_speech,omitempty"`
	Definitions    []string        `json:"definitions" bson:"definitions"`
	Examples       []string        `json:"examples,omitempty" bson:"examples,omitempty"`
	Pronunciations []Pronunciation `json:"pronunciations,omitempty" bson:"pronunciations,omitempty"`
	Related        []string        `json:"related,omitempty" bson:"related,omitempty"`
	Source         string          `json:"source" bson:"source"`
	SourceURL      string          `json:"source_url,omitempty" bson:"source_url,omitempty"`
	// SourceRevision is the raw source revision (Wiktionary page revision
	// id, or similar) — stored separately from the comparable content
	// fields per the plan, since a source can bump a revision without the
	// content we actually extract changing at all (a trivial re-save, a
	// change to an unrelated language section on the same page, ...).
	SourceRevision string    `json:"source_revision,omitempty" bson:"source_revision,omitempty"`
	License        string    `json:"license" bson:"license"`
	Attribution    string    `json:"attribution" bson:"attribution"`
	UpdatedAt      time.Time `json:"updated_at" bson:"updated_at"`
}

// entryID is deterministic so re-fetching the same word/language/source/POS
// upserts the same document instead of accumulating duplicates.
func entryID(source, language, wordKey, partOfSpeech string) string {
	pos := strings.ToLower(strings.Join(strings.Fields(partOfSpeech), "-"))
	if pos == "" {
		pos = "unknown"
	}
	// Escape the separator inside components so a word containing a
	// colon can never collide with another (source, language, word,
	// pos) tuple (D2-P2-10). Normal words keep their readable ID.
	esc := func(s string) string {
		s = strings.ReplaceAll(s, "%", "%25")
		return strings.ReplaceAll(s, ":", "%3A")
	}
	return fmt.Sprintf("%s:%s:%s:%s", esc(source), esc(language), esc(wordKey), esc(pos))
}

// canonicalContent is the subset of Entry that determines whether a
// re-fetch counts as "changed" for UpsertAll / events.dictionary.updated —
// deliberately excluding UpdatedAt and SourceRevision (see the Entry
// comment above).
type canonicalContent struct {
	PartOfSpeech   string          `json:"pos"`
	Definitions    []string        `json:"defs"`
	Examples       []string        `json:"examples"`
	Pronunciations []Pronunciation `json:"pron"`
	Related        []string        `json:"related"`
}

func (e Entry) canonicalJSON() []byte {
	b, _ := json.Marshal(canonicalContent{
		PartOfSpeech: e.PartOfSpeech, Definitions: e.Definitions, Examples: e.Examples,
		Pronunciations: e.Pronunciations, Related: e.Related,
	})
	return b
}

// contentEqual reports whether two entries carry the same dictionary
// content, ignoring bookkeeping fields (UpdatedAt, SourceRevision).
func (e Entry) contentEqual(o Entry) bool {
	return bytes.Equal(e.canonicalJSON(), o.canonicalJSON())
}

// normalizeWord validates and Unicode-normalizes a caller-supplied word.
// display is used for source lookups (case preserved — Wiktionary page
// titles are case-sensitive); key is the lowercase form used for storage
// keys and cache keys so "Cat" and "cat" hit the same entry.
func normalizeWord(raw string) (display, key string, err error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", "", fmt.Errorf("word is required")
	}
	// NFC: combining-mark sequences (common in Persian/Arabic input, e.g.
	// distinct codepoints for a base letter + diacritic) must compare equal
	// to their precomposed form, or the same word typed two ways would
	// silently miss the cache/store and look like two different words.
	normalized := norm.NFC.String(trimmed)
	runes := []rune(normalized)
	if len(runes) > maxWordRunes {
		return "", "", fmt.Errorf("word must be at most %d characters", maxWordRunes)
	}
	for _, r := range runes {
		if unicode.IsControl(r) {
			return "", "", fmt.Errorf("word must not contain control characters")
		}
	}
	return normalized, strings.ToLower(normalized), nil
}
