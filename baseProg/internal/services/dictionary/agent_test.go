package dictionary

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestSyncAgentNoOpWithoutWordsLanguagesOrProviders(t *testing.T) {
	store := newTestDictStore(t)
	published := false
	publish := func(string, []byte) error { published = true; return nil }

	cases := []*syncAgent{
		{words: nil, languages: []string{"en"}, providers: []provider{&fakeDictProvider{name: "mediawiki"}}, store: store, publish: publish},
		{words: []string{"cat"}, languages: nil, providers: []provider{&fakeDictProvider{name: "mediawiki"}}, store: store, publish: publish},
		{words: []string{"cat"}, languages: []string{"en"}, providers: nil, store: store, publish: publish},
	}
	for i, a := range cases {
		if err := a.Run(context.Background()); err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
	}
	if published {
		t.Fatal("no-op configuration should never publish")
	}
}

func TestSyncAgentFetchesUpsertsAndPublishesOnlyChanges(t *testing.T) {
	store := newTestDictStore(t)
	fake := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{
		"en/cat": {catEntry("mediawiki", "noun", "a feline")},
	}}
	var payloads [][]byte
	agent := &syncAgent{
		words: []string{"cat"}, languages: []string{"en"}, providers: []provider{fake}, store: store,
		timeout: time.Second, publish: func(_ string, b []byte) error { payloads = append(payloads, append([]byte(nil), b...)); return nil },
	}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("first run: %v", err)
	}
	if len(payloads) != 1 {
		t.Fatalf("expected one publish for new content, got %d", len(payloads))
	}
	var changed map[string]Entry
	if err := json.Unmarshal(payloads[0], &changed); err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 changed entry, got %+v", changed)
	}

	// Re-run with identical content: store already has it, so UpsertAll
	// must report zero changes, and nothing should publish again.
	payloads = nil
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if len(payloads) != 0 {
		t.Fatalf("expected no publish for unchanged content, got %d", len(payloads))
	}

	stored, err := store.ByWord(context.Background(), "cat", "en", "")
	if err != nil || len(stored) != 1 {
		t.Fatalf("stored=%v err=%v", stored, err)
	}
}

func TestSyncAgentTriesFallbackProviderPerLanguage(t *testing.T) {
	store := newTestDictStore(t)
	miss := &fakeDictProvider{name: "mediawiki", err: errProviderNotFound}
	fallback := &fakeDictProvider{name: "dictionaryapi", entries: map[string][]Entry{
		"en/cat": {catEntry("dictionaryapi", "noun", "an animal")},
	}}
	agent := &syncAgent{
		words: []string{"cat"}, languages: []string{"en"}, providers: []provider{miss, fallback}, store: store,
		timeout: time.Second, publish: func(string, []byte) error { ; return nil },
	}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if miss.calls != 1 || fallback.calls != 1 {
		t.Fatalf("miss.calls=%d fallback.calls=%d", miss.calls, fallback.calls)
	}
	stored, err := store.ByWord(context.Background(), "cat", "en", "dictionaryapi")
	if err != nil || len(stored) != 1 {
		t.Fatalf("stored=%v err=%v", stored, err)
	}
}

func TestSyncAgentSkipsInvalidWordsWithoutFailingTheRun(t *testing.T) {
	store := newTestDictStore(t)
	fake := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{
		"en/cat": {catEntry("mediawiki", "noun", "a feline")},
	}}
	agent := &syncAgent{
		words:     []string{"", "cat"}, // "" fails normalizeWord and must just be skipped
		languages: []string{"en"}, providers: []provider{fake}, store: store,
		timeout: time.Second, publish: func(string, []byte) error { ; return nil },
	}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	stored, err := store.ByWord(context.Background(), "cat", "en", "")
	if err != nil || len(stored) != 1 {
		t.Fatalf("stored=%v err=%v", stored, err)
	}
}

func TestSyncAgentNameAndInterval(t *testing.T) {
	a := &syncAgent{interval: 12 * time.Hour}
	if a.Name() != "dictionary-sync" {
		t.Fatalf("Name=%q", a.Name())
	}
	if a.Interval() != 12*time.Hour {
		t.Fatalf("Interval=%v", a.Interval())
	}
}
