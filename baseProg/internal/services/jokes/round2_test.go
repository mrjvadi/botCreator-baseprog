package jokes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func round2Joke(id, text string, safe bool, source string) Joke {
	return Joke{ID: id, Text: text, Language: "en", Category: "general", Safe: safe,
		Source: source, License: "x", UpdatedAt: time.Now()}
}

func round2CorpusFile(t *testing.T, jokesJSON string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fa.json")
	content := `{"language":"en","license":"x","attribution":"fixture","jokes":[` + jokesJSON + `]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Inspector probe (checkpoint 84): inside one corpus file the same text
// first safe:false then safe:true came out Safe:true. The restrictive
// mark must win in both orders inside the file.
func TestRound2CorpusDuplicateRestrictiveBothOrders(t *testing.T) {
	for name, jokesJSON := range map[string]string{
		"unsafe first": `{"text":"same","safe":false},{"text":"same","safe":true}`,
		"safe first":   `{"text":"same","safe":true},{"text":"same","safe":false}`,
	} {
		p := &corpusProvider{path: round2CorpusFile(t, jokesJSON)}
		out, err := p.FetchAll(context.Background())
		if err != nil || len(out) != 1 {
			t.Fatalf("%s: out=%v err=%v", name, out, err)
		}
		for _, j := range out {
			if j.Safe {
				t.Fatalf("%s: duplicate merged to Safe:true", name)
			}
		}
	}
}

// Same restrictive merge inside JokeAPI duplicates.
func TestRound2JokeAPIDuplicateRestrictive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":false,"amount":2,"jokes":[
			{"type":"single","joke":"same","category":"Misc","safe":true,"lang":"en"},
			{"type":"single","joke":"same","category":"Misc","safe":false,"lang":"en"}]}`))
	}))
	defer server.Close()
	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10}
	out, err := p.FetchAll(context.Background())
	if err != nil || len(out) != 1 {
		t.Fatalf("out=%v err=%v", out, err)
	}
	for _, j := range out {
		if j.Safe {
			t.Fatal("jokeapi duplicate merged to Safe:true")
		}
	}
}

// Inspector probe (checkpoint 84): safe copy first, unsafe corpus copy
// second (and the reverse) with one other safe joke: the cycle succeeded
// but the unsafe joke stayed in Mongo. In both orders the unsafe joke
// must be deleted from Mongo and Elasticsearch, never indexed, never
// hydrated, and never served from the search cache.
func TestRound2UnsafeNeverResurrectedAnyOrder(t *testing.T) {
	for _, order := range []string{"safe first", "unsafe first"} {
		t.Run(order, func(t *testing.T) {
			store := newTestStore(t)
			ctx := context.Background()
			sharedID := contentID("en", "same")
			unsafeCopy := round2Joke(sharedID, "same", false, "corpus")
			safeCopy := round2Joke(sharedID, "same", true, "icanhazdadjoke")
			other := round2Joke(contentID("en", "other"), "other", true, "icanhazdadjoke")
			// Previously stored as safe; this cycle marks it unsafe.
			storedSafe := safeCopy
			if _, err := store.UpsertAll(ctx, map[string]Joke{sharedID: storedSafe}); err != nil {
				t.Fatal(err)
			}
			corpusPath := round2CorpusFile(t, `{"text":"same","safe":false}`)
			corpus := &corpusProvider{path: corpusPath}
			remote := fakeFetcher{name: "icanhazdadjoke", jokes: map[string]Joke{sharedID: safeCopy, other.ID: other}}
			providers := []jokeFetcher{remote, corpus}
			if order == "unsafe first" {
				providers = []jokeFetcher{corpus, remote}
			}
			// Capture ES bulk bodies: delete must carry the unsafe ID and
			// no index action may carry it.
			var bulkBodies []string
			es := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if strings.Contains(r.URL.Path, "_bulk") {
					bulkBodies = append(bulkBodies, string(body))
					_, _ = w.Write([]byte(`{"errors":false}`))
					return
				}
				// _search: return both IDs; hydrate must drop the unsafe one.
				_, _ = w.Write([]byte(fmt.Sprintf(
					`{"hits":{"hits":[{"_id":%q},{"_id":%q}]}}`, sharedID, other.ID)))
			})
			store.es = es
			// Prime the search cache at the current version with a
			// poisoned payload containing the unsafe joke.
			mr, err := miniredis.Run()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(mr.Close)
			cache := redis.NewClient(&redis.Options{Addr: mr.Addr()})
			t.Cleanup(func() { cache.Close() })
			svc := &Service{store: store, cache: cache, defaultLanguage: "en"}
			f := Filter{Language: "en", Safe: svc.resolveSafe(nil), Limit: 20}
			poison, _ := json.Marshal(map[string]any{"count": 1, "jokes": []Joke{unsafeCopy}})
			if err := cache.Set(ctx, jokeCacheKey("search", "", f, 0), poison, cacheTTL).Err(); err != nil {
				t.Fatal(err)
			}
			// A pre-version key must never be read either.
			if err := cache.Set(ctx, "jokes:search:legacy", poison, cacheTTL).Err(); err != nil {
				t.Fatal(err)
			}

			agent := &syncAgent{providers: providers, store: store, es: es, cache: cache,
				allowUnsafe: false, timeout: time.Minute}
			if err := agent.Run(ctx); err != nil {
				t.Fatalf("cycle with one safe joke must succeed: %v", err)
			}
			if _, ok, _ := store.Get(ctx, sharedID); ok {
				t.Fatal("unsafe joke stayed in Mongo")
			}
			if _, ok, _ := store.Get(ctx, other.ID); !ok {
				t.Fatal("safe joke not stored")
			}
			joined := strings.Join(bulkBodies, "\n")
			if !strings.Contains(joined, `"delete"`) || !strings.Contains(joined, sharedID) {
				t.Fatalf("ES delete for unsafe joke missing: %s", joined)
			}
			for _, body := range bulkBodies {
				if strings.Contains(body, `"index"`) && strings.Contains(body, sharedID) {
					t.Fatalf("unsafe joke indexed into ES: %s", body)
				}
			}
			safe := true
			hydrated, err := store.hydrate(ctx, []string{sharedID, other.ID}, Filter{Safe: &safe})
			if err != nil || len(hydrated) != 1 || hydrated[0].ID != other.ID {
				t.Fatalf("hydrate leaked unsafe: %v %v", hydrated, err)
			}
			// Search must not serve the poisoned cache entry: the cycle
			// bumped the cache version, so search re-reads ES+Mongo.
			out, err := svc.search(ctx, []byte(`{"language":"en"}`))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(out), sharedID) || !strings.Contains(string(out), other.ID) {
				t.Fatalf("search served unsafe from cache or lost safe: %s", out)
			}
		})
	}
}

// Inspector probe (checkpoint 84): empty corpus + second provider down
// errored but had already deleted the stored corpus joke. A failed
// cycle applies no deletion; the previous corpus stays intact.
func TestRound2EmptyCorpusFailedCycleDeletesNothing(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	kept := round2Joke(contentID("en", "kept"), "kept", true, "corpus")
	if _, err := store.UpsertAll(ctx, map[string]Joke{kept.ID: kept}); err != nil {
		t.Fatal(err)
	}
	emptyPath := round2CorpusFile(t, ``)
	agent := &syncAgent{providers: []jokeFetcher{
		&corpusProvider{path: emptyPath},
		fakeFetcher{name: "icanhazdadjoke", err: fmt.Errorf("down")},
	}, store: store, timeout: time.Minute}
	if err := agent.Run(ctx); err == nil {
		t.Fatal("empty corpus + provider down reported success")
	}
	if _, ok, _ := store.Get(ctx, kept.ID); !ok {
		t.Fatal("failed cycle deleted the previous corpus joke")
	}
}

// Empty corpus beside a healthy provider: the cycle succeeds for the
// healthy provider but corpus reconciliation must not run off the
// empty (incomplete) corpus.
func TestRound2EmptyCorpusBesideHealthyProviderKeepsCorpus(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	kept := round2Joke(contentID("en", "kept"), "kept", true, "corpus")
	if _, err := store.UpsertAll(ctx, map[string]Joke{kept.ID: kept}); err != nil {
		t.Fatal(err)
	}
	other := round2Joke(contentID("en", "other"), "other", true, "icanhazdadjoke")
	agent := &syncAgent{providers: []jokeFetcher{
		&corpusProvider{path: round2CorpusFile(t, ``)},
		fakeFetcher{name: "icanhazdadjoke", jokes: map[string]Joke{other.ID: other}},
	}, store: store, timeout: time.Minute}
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("healthy provider cycle: %v", err)
	}
	if _, ok, _ := store.Get(ctx, kept.ID); !ok {
		t.Fatal("empty corpus reconciliation deleted stored corpus joke")
	}
	if _, ok, _ := store.Get(ctx, other.ID); !ok {
		t.Fatal("healthy provider joke not stored")
	}
}

// A cycle where every accepted joke is unsafe fails and applies no
// deletion; the next successful cycle applies the removal.
func TestRound2FailedCycleNoDeletionThenSuccessDeletes(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	sharedID := contentID("en", "same")
	stored := round2Joke(sharedID, "same", true, "corpus")
	removed := round2Joke(contentID("en", "gone"), "gone", true, "corpus")
	if _, err := store.UpsertAll(ctx, map[string]Joke{sharedID: stored, removed.ID: removed}); err != nil {
		t.Fatal(err)
	}
	corpusPath := round2CorpusFile(t, `{"text":"same","safe":false}`)
	agent := &syncAgent{providers: []jokeFetcher{&corpusProvider{path: corpusPath}},
		store: store, timeout: time.Minute}
	if err := agent.Run(ctx); err == nil {
		t.Fatal("all-unsafe cycle reported success")
	}
	if _, ok, _ := store.Get(ctx, sharedID); !ok {
		t.Fatal("failed cycle deleted unsafe-marked joke")
	}
	if _, ok, _ := store.Get(ctx, removed.ID); !ok {
		t.Fatal("failed cycle deleted corpus-removed joke")
	}
	// Next cycle succeeds with a safe joke: removals now apply.
	other := round2Joke(contentID("en", "other"), "other", true, "icanhazdadjoke")
	agent.providers = append(agent.providers,
		fakeFetcher{name: "icanhazdadjoke", jokes: map[string]Joke{other.ID: other}})
	if err := agent.Run(ctx); err != nil {
		t.Fatalf("successful cycle: %v", err)
	}
	if _, ok, _ := store.Get(ctx, sharedID); ok {
		t.Fatal("unsafe joke stayed after successful cycle")
	}
	if _, ok, _ := store.Get(ctx, removed.ID); ok {
		t.Fatal("corpus-removed joke stayed after successful cycle")
	}
}

// With allowUnsafe on, the restrictive merge still wins: the stored
// copy is Safe:false, never upgraded by a safe copy in any order.
func TestRound2AllowUnsafeStillRestrictive(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	sharedID := contentID("en", "same")
	safeCopy := round2Joke(sharedID, "same", true, "icanhazdadjoke")
	unsafeCopy := round2Joke(sharedID, "same", false, "corpus")
	agent := &syncAgent{providers: []jokeFetcher{
		fakeFetcher{name: "icanhazdadjoke", jokes: map[string]Joke{sharedID: safeCopy}},
		fakeFetcher{name: "corpus:x", jokes: map[string]Joke{sharedID: unsafeCopy}},
	}, store: store, allowUnsafe: true, timeout: time.Minute}
	if err := agent.Run(ctx); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get(ctx, sharedID)
	if err != nil || !ok || got.Safe {
		t.Fatalf("allowUnsafe merge upgraded safety: %+v ok=%v err=%v", got, ok, err)
	}
}
