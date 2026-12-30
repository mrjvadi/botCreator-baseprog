package dictionary

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testMediaWiki(server *httptest.Server) *mediaWikiProvider {
	return &mediaWikiProvider{baseURL: server.URL, userAgent: "fixture-agent", http: server.Client(), retryBase: time.Millisecond}
}

// fixtureCatDefinition mirrors the real shape of
// https://en.wiktionary.org/api/rest_v1/page/definition/cat verified live
// before writing this test: a top-level map keyed by language code (or
// "other" for minority languages, where the block's own "language" field
// carries the real name), each holding partOfSpeech/language/definitions
// blocks, definitions carrying raw Parsoid HTML.
const fixtureCatDefinition = `{
  "en": [
    {
      "partOfSpeech": "Noun",
      "language": "English",
      "definitions": [
        {"definition": "A <a href=\"/wiki/mammal\">mammal</a> of the family <b>Felidae</b>.", "examples": ["civet <b>cat</b>"]},
        {"definition": "<script>alert(1)</script>"}
      ]
    },
    {
      "partOfSpeech": "Verb",
      "language": "English",
      "definitions": [
        {"definition": "To <i>hoist</i> (an anchor)."}
      ]
    }
  ],
  "other": [
    {"partOfSpeech": "Noun", "language": "Central Kurdish", "definitions": [{"definition": "irrelevant"}]}
  ]
}`

func TestMediaWikiLookupParsesAndSanitizesRealShape(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/rest_v1/page/definition/cat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Etag", `W/"92427995/28fd23c0-ab39-11f1-a238-7dc7b4ecf101"`)
		w.Write([]byte(fixtureCatDefinition))
	}))
	defer server.Close()

	entries, err := testMediaWiki(server).Lookup(context.Background(), "cat", "en")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected 2 senses (noun/verb), got %d: %+v", len(entries), entries)
	}
	var noun *Entry
	for i := range entries {
		if entries[i].PartOfSpeech == "noun" {
			noun = &entries[i]
		}
		if entries[i].Language != "en" {
			t.Fatalf("entry language should be the requested code, got %q", entries[i].Language)
		}
		if entries[i].SourceRevision != "92427995" {
			t.Fatalf("expected revision extracted from Etag, got %q", entries[i].SourceRevision)
		}
	}
	if noun == nil {
		t.Fatal("noun sense missing")
	}
	// The <script> definition must have been sanitized away entirely (not
	// merely escaped) and the surviving definition must carry only text.
	for _, d := range noun.Definitions {
		if containsAny(d, "<a", "<b", "<script", "alert(") {
			t.Fatalf("unsanitized markup in definition: %q", d)
		}
	}
	if len(noun.Definitions) != 1 {
		t.Fatalf("expected the script-only definition to be dropped, got %v", noun.Definitions)
	}
	if len(noun.Examples) != 1 || containsAny(noun.Examples[0], "<b") {
		t.Fatalf("examples not sanitized: %v", noun.Examples)
	}
}

func TestMediaWikiLookupNeverSubstitutesAnotherLanguage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(fixtureCatDefinition))
	}))
	defer server.Close()

	// "fr" has no block at all in the fixture — must be a clean miss, never
	// backfilled from the "en" or "other" blocks that do exist.
	_, err := testMediaWiki(server).Lookup(context.Background(), "cat", "fr")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestMediaWikiLookupUnknownLanguageCodeIsProviderMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not call the network for an unregistered language code")
	}))
	defer server.Close()
	_, err := testMediaWiki(server).Lookup(context.Background(), "cat", "zz")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestMediaWikiLookup404IsProviderNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	_, err := testMediaWiki(server).Lookup(context.Background(), "xyznonexistentword", "en")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestMediaWikiLookupMalformedJSONIsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"en": [{"partOfSpeech":`)) // truncated
	}))
	defer server.Close()
	_, err := testMediaWiki(server).Lookup(context.Background(), "cat", "en")
	if err == nil || errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected a decode error distinct from errProviderNotFound, got %v", err)
	}
}

func TestMediaWikiLookupAllDefinitionsSanitizedAwayIsProviderMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"en":[{"partOfSpeech":"Noun","language":"English","definitions":[{"definition":"<script>only()</script>"}]}]}`))
	}))
	defer server.Close()
	_, err := testMediaWiki(server).Lookup(context.Background(), "ghost", "en")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound when sanitization empties every definition, got %v", err)
	}
}

func TestMediaWikiGetJSONRetries429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`{"en":[{"partOfSpeech":"Noun","language":"English","definitions":[{"definition":"ok"}]}]}`))
	}))
	defer server.Close()
	entries, err := testMediaWiki(server).Lookup(context.Background(), "cat", "en")
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%v err=%v", entries, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected one retry, got %d calls", calls.Load())
	}
}

func TestMediaWikiGetJSONGivesUpOn4xxWithoutRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	_, err := testMediaWiki(server).Lookup(context.Background(), "cat", "en")
	if err == nil {
		t.Fatal("expected error")
	}
	if calls.Load() != 1 {
		t.Fatalf("expected no retry on 400, got %d calls", calls.Load())
	}
}

// --- Search -----------------------------------------------------------

func TestMediaWikiSearchSanitizesTitlesDedupesAndCaps(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"search":[{"title":"cat"},{"title":"<b>catalog</b>"},{"title":"cat"},{"title":"category"}]}}`))
	}))
	defer server.Close()
	words, err := testMediaWiki(server).Search(context.Background(), "cat", 2, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(words) != 2 {
		t.Fatalf("expected cap of 2, got %v", words)
	}
	if words[0] != "cat" || words[1] != "catalog" {
		t.Fatalf("unexpected/unsanitized/undeduped results: %v", words)
	}
}

func TestMediaWikiSearchEmptyResultsReturnsEmptyNotError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"query":{"search":[]}}`))
	}))
	defer server.Close()
	words, err := testMediaWiki(server).Search(context.Background(), "zzzznotarealprefix", 10, 0)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(words) != 0 {
		t.Fatalf("expected empty result, got %v", words)
	}
}

func TestMediaWikiSearchPaginatesViaOffset(t *testing.T) {
	var gotOffset, gotLimit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, _ := url.ParseQuery(r.URL.RawQuery)
		gotOffset = q.Get("sroffset")
		gotLimit = q.Get("srlimit")
		w.Write([]byte(`{"query":{"search":[{"title":"page2word"}]}}`))
	}))
	defer server.Close()
	words, err := testMediaWiki(server).Search(context.Background(), "cat", 5, 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if gotOffset != "10" || gotLimit != "5" {
		t.Fatalf("expected sroffset=10&srlimit=5, got sroffset=%q srlimit=%q", gotOffset, gotLimit)
	}
	if len(words) != 1 || words[0] != "page2word" {
		t.Fatalf("got=%v", words)
	}
}

func TestMediaWikiSearchOmitsOffsetWhenZero(t *testing.T) {
	sawOffset := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q, _ := url.ParseQuery(r.URL.RawQuery)
		if q.Get("sroffset") != "" {
			sawOffset = true
		}
		w.Write([]byte(`{"query":{"search":[]}}`))
	}))
	defer server.Close()
	if _, err := testMediaWiki(server).Search(context.Background(), "cat", 5, 0); err != nil {
		t.Fatal(err)
	}
	if sawOffset {
		t.Fatal("sroffset should be omitted when skip is 0")
	}
}

func TestMediaWikiSearchEmptyQueryReturnsNil(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("should not call the network for an empty/sanitized-to-empty query")
	}))
	defer server.Close()
	words, err := testMediaWiki(server).Search(context.Background(), "!!!***", 10, 0)
	if err != nil || words != nil {
		t.Fatalf("words=%v err=%v", words, err)
	}
}

func TestSanitizeSearchQueryStripsOperatorsAndBoundsLength(t *testing.T) {
	// Quotes/colons/wildcards are CirrusSearch operator syntax and must be
	// stripped; bare letters like "OR" are fine to keep as plain text.
	got := sanitizeSearchQuery(`cat" OR "dog`)
	if containsAny(got, `"`) {
		t.Fatalf("quotes not stripped: %q", got)
	}
	long := sanitizeSearchQuery(strings.Repeat("a", maxWordRunes*2))
	if len([]rune(long)) > maxWordRunes {
		t.Fatalf("query not bounded: %d runes", len([]rune(long)))
	}
}
