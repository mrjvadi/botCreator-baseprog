package dictionary

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var dictMongoOnce sync.Once
var dictMongoClient *mongo.Client
var dictMongoErr error

func testMongoClient(t *testing.T) *mongo.Client {
	t.Helper()
	dictMongoOnce.Do(func() {
		raw := os.Getenv("MONGO_TEST_URL")
		if raw == "" {
			raw = "mongodb://127.0.0.1:27018"
		}
		client, err := mongo.Connect(options.Client().ApplyURI(raw))
		if err != nil {
			dictMongoErr = err
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := client.Ping(ctx, nil); err != nil {
			dictMongoErr = err
			return
		}
		dictMongoClient = client
	})
	if dictMongoErr != nil {
		t.Skipf("mongo not reachable: %v", dictMongoErr)
	}
	return dictMongoClient
}

func newTestDictStore(t *testing.T) *Store {
	t.Helper()
	name := "dict_" + strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	if len(name) > 60 {
		name = name[:60]
	}
	coll := testMongoClient(t).Database(name).Collection("dictionary_entries")
	t.Cleanup(func() { coll.Database().Drop(context.Background()) })
	store, err := NewStore(context.Background(), coll)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store
}

func TestStoreUpsertAllDetectsContentChangesIgnoresBookkeeping(t *testing.T) {
	ctx := context.Background()
	s := newTestDictStore(t)
	e := Entry{
		ID: entryID("mediawiki", "en", "cat", "noun"), Word: "cat", WordKey: "cat", Language: "en",
		PartOfSpeech: "noun", Definitions: []string{"a feline"}, Source: "mediawiki",
		SourceRevision: "rev1", License: "CC BY-SA 4.0", UpdatedAt: time.Now(),
	}
	changed, err := s.UpsertAll(ctx, map[string]Entry{e.ID: e})
	if err != nil || len(changed) != 1 {
		t.Fatalf("first upsert changed=%v err=%v", changed, err)
	}

	// Re-fetch with a bumped revision and newer timestamp but identical
	// dictionary content — must NOT be reported as changed.
	same := e
	same.SourceRevision = "rev2"
	same.UpdatedAt = e.UpdatedAt.Add(time.Hour)
	changed, err = s.UpsertAll(ctx, map[string]Entry{e.ID: same})
	if err != nil || len(changed) != 0 {
		t.Fatalf("revision/timestamp-only update changed=%v err=%v", changed, err)
	}

	// A real content edit must be reported.
	edited := same
	edited.Definitions = []string{"a small domesticated feline"}
	changed, err = s.UpsertAll(ctx, map[string]Entry{e.ID: edited})
	if err != nil || len(changed) != 1 {
		t.Fatalf("content update changed=%v err=%v", changed, err)
	}
}

func TestStoreByWordFiltersByLanguageAndSource(t *testing.T) {
	ctx := context.Background()
	s := newTestDictStore(t)
	entries := map[string]Entry{
		entryID("mediawiki", "en", "cat", "noun"):     {ID: entryID("mediawiki", "en", "cat", "noun"), Word: "cat", WordKey: "cat", Language: "en", PartOfSpeech: "noun", Definitions: []string{"a feline"}, Source: "mediawiki"},
		entryID("mediawiki", "en", "cat", "verb"):     {ID: entryID("mediawiki", "en", "cat", "verb"), Word: "cat", WordKey: "cat", Language: "en", PartOfSpeech: "verb", Definitions: []string{"to hoist"}, Source: "mediawiki"},
		entryID("dictionaryapi", "en", "cat", "noun"): {ID: entryID("dictionaryapi", "en", "cat", "noun"), Word: "cat", WordKey: "cat", Language: "en", PartOfSpeech: "noun", Definitions: []string{"an animal"}, Source: "dictionaryapi"},
		entryID("mediawiki", "fa", "cat", "noun"):     {ID: entryID("mediawiki", "fa", "cat", "noun"), Word: "cat", WordKey: "cat", Language: "fa", PartOfSpeech: "noun", Definitions: []string{"گربه"}, Source: "mediawiki"},
	}
	if _, err := s.UpsertAll(ctx, entries); err != nil {
		t.Fatal(err)
	}

	all, err := s.ByWord(ctx, "cat", "en", "")
	if err != nil || len(all) != 3 {
		t.Fatalf("all en entries: got %d err=%v", len(all), err)
	}
	// sorted by part_of_speech: noun, noun, verb
	if all[0].PartOfSpeech != "noun" || all[len(all)-1].PartOfSpeech != "verb" {
		t.Fatalf("unexpected sort order: %+v", all)
	}

	filtered, err := s.ByWord(ctx, "cat", "en", "mediawiki")
	if err != nil || len(filtered) != 2 {
		t.Fatalf("source-filtered: got %d err=%v", len(filtered), err)
	}
	for _, e := range filtered {
		if e.Source != "mediawiki" {
			t.Fatalf("leaked non-mediawiki entry: %+v", e)
		}
	}

	fa, err := s.ByWord(ctx, "cat", "fa", "")
	if err != nil || len(fa) != 1 || fa[0].Language != "fa" {
		t.Fatalf("fa entries: got %+v err=%v", fa, err)
	}

	none, err := s.ByWord(ctx, "nonexistentword", "en", "")
	if err != nil || len(none) != 0 {
		t.Fatalf("expected empty result for unknown word, got %v err=%v", none, err)
	}
}

func TestStoreUpsertAllHandlesEmptyBatch(t *testing.T) {
	s := newTestDictStore(t)
	changed, err := s.UpsertAll(context.Background(), map[string]Entry{})
	if err != nil || len(changed) != 0 {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
}
