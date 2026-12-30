package dictionary

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testDictAPI(server *httptest.Server) *dictionaryAPIProvider {
	return &dictionaryAPIProvider{baseURL: server.URL, userAgent: "fixture-agent", http: server.Client(), retryBase: time.Millisecond}
}

// fixtureCatEntry is trimmed from the real, live-verified shape of
// https://api.dictionaryapi.dev/api/v2/entries/en/cat.
const fixtureCatEntry = `[{
  "word": "cat",
  "phonetic": "/kat/",
  "phonetics": [
    {"text": "/kat/", "audio": "https://api.dictionaryapi.dev/media/pronunciations/en/cat-uk.mp3"},
    {"text": "/kat/", "audio": "https://api.dictionaryapi.dev/media/pronunciations/en/cat-uk.mp3"}
  ],
  "meanings": [
    {
      "partOfSpeech": "noun",
      "definitions": [
        {"definition": "An animal of the family <b>Felidae</b>:", "synonyms": ["felid"], "antonyms": []},
        {"definition": "<script>alert(1)</script>", "example": "A vagina, a vulva."}
      ],
      "synonyms": ["feline"],
      "antonyms": []
    },
    {
      "partOfSpeech": "verb",
      "definitions": [{"definition": "To hoist (the anchor)."}],
      "synonyms": [],
      "antonyms": []
    }
  ],
  "license": {"name": "CC BY-SA 3.0", "url": "https://creativecommons.org/licenses/by-sa/3.0"},
  "sourceUrls": ["https://en.wiktionary.org/wiki/cat"]
}]`

func TestDictionaryAPILookupParsesRealShapeAndSanitizes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/en/cat" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Write([]byte(fixtureCatEntry))
	}))
	defer server.Close()

	entries, err := testDictAPI(server).Lookup(context.Background(), "cat", "en")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected noun+verb entries, got %d: %+v", len(entries), entries)
	}
	var noun *Entry
	for i := range entries {
		if entries[i].PartOfSpeech == "noun" {
			noun = &entries[i]
		}
		if entries[i].License != "CC BY-SA 3.0" {
			t.Fatalf("license not propagated: %q", entries[i].License)
		}
		if entries[i].SourceURL != "https://en.wiktionary.org/wiki/cat" {
			t.Fatalf("source URL not propagated: %q", entries[i].SourceURL)
		}
	}
	if noun == nil {
		t.Fatal("noun entry missing")
	}
	for _, d := range noun.Definitions {
		if containsAny(d, "<script", "<b", "alert(") {
			t.Fatalf("unsanitized definition: %q", d)
		}
	}
	if len(noun.Definitions) != 1 {
		// the second definition sanitizes to an empty definition string
		// with an example but no usable definition text — dropped.
		t.Fatalf("expected script-only definition dropped, got %v", noun.Definitions)
	}
	if len(noun.Related) == 0 || !containsAny(strings.Join(noun.Related, ","), "felid", "feline") {
		t.Fatalf("expected synonyms folded into related: %v", noun.Related)
	}
	// phonetics deduped across the two identical entries in the fixture
	if len(noun.Pronunciations) != 1 {
		t.Fatalf("expected deduped pronunciations, got %v", noun.Pronunciations)
	}
}

func TestDictionaryAPILookupRejectsNonEnglishWithoutNetworkCall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatal("dictionaryapi.dev only documents English; must not call the network for other languages")
	}))
	defer server.Close()
	_, err := testDictAPI(server).Lookup(context.Background(), "cat", "fa")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestDictionaryAPILookup404IsProviderNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()
	_, err := testDictAPI(server).Lookup(context.Background(), "xyznonexistentword", "en")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestDictionaryAPILookupEmptyArrayIsProviderNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[]`))
	}))
	defer server.Close()
	_, err := testDictAPI(server).Lookup(context.Background(), "ghost", "en")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestDictionaryAPILookupMalformedJSONIsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"not":"an array"`))
	}))
	defer server.Close()
	_, err := testDictAPI(server).Lookup(context.Background(), "cat", "en")
	if err == nil || errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected a decode error distinct from errProviderNotFound, got %v", err)
	}
}

func TestDictionaryAPILookupAllDefinitionsSanitizedAwayIsProviderMiss(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[{"word":"ghost","meanings":[{"partOfSpeech":"noun","definitions":[{"definition":"<script>x()</script>"}]}]}]`))
	}))
	defer server.Close()
	_, err := testDictAPI(server).Lookup(context.Background(), "ghost", "en")
	if !errors.Is(err, errProviderNotFound) {
		t.Fatalf("expected errProviderNotFound, got %v", err)
	}
}

func TestDictionaryAPIRetries429ThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Write([]byte(`[{"word":"cat","meanings":[{"partOfSpeech":"noun","definitions":[{"definition":"ok"}]}]}]`))
	}))
	defer server.Close()
	entries, err := testDictAPI(server).Lookup(context.Background(), "cat", "en")
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries=%v err=%v", entries, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected one retry, got %d", calls.Load())
	}
}
