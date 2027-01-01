package jokes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
	"go.mongodb.org/mongo-driver/v2/bson"

	"baseprog/internal/core"
)

type fakeFetcher struct {
	name  string
	jokes map[string]Joke
	err   error
}

func (f fakeFetcher) Name() string { return f.name }
func (f fakeFetcher) FetchAll(context.Context) (map[string]Joke, error) {
	return f.jokes, f.err
}

func TestWave1MergeMostRestrictiveAndCorpusReconcile(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	shared := Joke{ID: "shared", Text: "same", Language: "en", Category: "general", Safe: false, Source: "corpus", License: "x", UpdatedAt: time.Now()}
	safeCopy := shared
	safeCopy.Safe = true
	safeCopy.Source = "icanhazdadjoke"
	removed := Joke{ID: "removed", Text: "gone", Language: "fa", Category: "general", Safe: true, Source: "corpus", License: "x", UpdatedAt: time.Now()}
	if _, err := store.UpsertAll(ctx, map[string]Joke{removed.ID: removed, shared.ID: shared}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	corpusPath := filepath.Join(dir, "fa.json")
	// Corpus now contains only the unsafe shared joke; removed is gone.
	content := `{"language":"en","license":"x","attribution":"fixture","jokes":[{"text":"same","category":"general","safe":false}]}`
	if err := os.WriteFile(corpusPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	// contentID of "same"/en must match shared id for merge; use fetched map directly via corpus file id.
	corpusID := contentID("en", "same")
	shared.ID = corpusID
	safeCopy.ID = corpusID
	if _, err := store.UpsertAll(ctx, map[string]Joke{corpusID: shared}); err != nil {
		t.Fatal(err)
	}
	agent := &syncAgent{
		providers: []jokeFetcher{
			&corpusProvider{path: corpusPath},
			fakeFetcher{name: "icanhazdadjoke", jokes: map[string]Joke{corpusID: safeCopy}},
		},
		store: store, allowUnsafe: false, timeout: time.Minute,
	}
	// All fetched jokes are unsafe, so the cycle reports failure rather
	// than success. Round 2 (checkpoint 84): a failed cycle applies no
	// deletion and the previous corpus stays intact; read paths still
	// filter the unsafe joke, and the next successful cycle removes it
	// (see TestRound2FailedCycleNoDeletionThenSuccessDeletes).
	if err := agent.Run(ctx); err == nil {
		t.Fatal("all-unsafe cycle reported success")
	}
	if _, ok, _ := store.Get(ctx, corpusID); !ok {
		t.Fatal("failed cycle deleted the unsafe-marked joke")
	}
	if _, ok, _ := store.Get(ctx, "removed"); !ok {
		t.Fatal("failed cycle deleted the corpus-removed joke")
	}
}

func TestWave1ItemUnsafeNeedsExplicitSafeFalse(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	j := Joke{ID: "unsafe1", Text: "dark", Language: "en", Category: "dark", Safe: false, Source: "x", License: "x", UpdatedAt: time.Now()}
	if _, err := store.UpsertAll(ctx, map[string]Joke{j.ID: j}); err != nil {
		t.Fatal(err)
	}
	s := &Service{store: store, allowUnsafe: true}
	for _, raw := range []string{`{"id":"unsafe1"}`, `{"id":"unsafe1","safe":true}`} {
		if _, err := s.item(ctx, []byte(raw)); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("%s err=%v", raw, err)
		}
	}
	out, err := s.item(ctx, []byte(`{"id":"unsafe1","safe":false}`))
	if err != nil || !strings.Contains(string(out), "dark") {
		t.Fatalf("explicit safe:false: %s %v", out, err)
	}
}

func TestWave1ElasticErrorGenericAndHydrateFilter(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	j := Joke{ID: "u1", Text: "dark", Language: "en", Category: "dark", Safe: false, Source: "x", License: "x", UpdatedAt: time.Now()}
	if _, err := store.UpsertAll(ctx, map[string]Joke{j.ID: j}); err != nil {
		t.Fatal(err)
	}
	safe := true
	out, err := store.hydrate(ctx, []string{"u1"}, Filter{Safe: &safe})
	if err != nil || len(out) != 0 {
		t.Fatalf("hydrate leaked unsafe: %v %v", out, err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		_, _ = w.Write([]byte(strings.Repeat("cluster-secret-detail ", 10000)))
	}))
	defer server.Close()
	es, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	if err != nil {
		t.Fatal(err)
	}
	store.es = es
	_, err = store.Search(ctx, Filter{Query: "x", Safe: &safe, Limit: 10})
	if err == nil || strings.Contains(err.Error(), "cluster-secret") {
		t.Fatalf("es error leaked body: %v", err)
	}
}

func TestWave1JokeAPIStatusHandling(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(500)
		_, _ = w.Write([]byte(`{"error":true,"message":"boom"}`))
	}))
	defer server.Close()
	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10}
	if _, err := p.FetchAll(context.Background()); err == nil {
		t.Fatal("jokeapi 500 counted as no jokes")
	}
	if calls < 2 {
		t.Fatalf("jokeapi 500 not retried, calls=%d", calls)
	}
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"error":true,"message":"no matching joke"}`))
	}))
	defer server2.Close()
	p.baseURL, p.http = server2.URL, server2.Client()
	out, err := p.FetchAll(context.Background())
	if err != nil || len(out) != 0 {
		t.Fatalf("jokeapi 400 error:true: %v %v", out, err)
	}
}

func TestWave1AllProvidersFailIsError(t *testing.T) {
	store := newTestStore(t)
	agent := &syncAgent{providers: []jokeFetcher{fakeFetcher{name: "x", err: fmt.Errorf("down")}}, store: store, timeout: time.Minute}
	if err := agent.Run(context.Background()); err == nil {
		t.Fatal("all providers failed but cycle succeeded")
	}
}

func TestWave1RecordMeasurement(t *testing.T) {
	text := strings.Repeat("joke ", 300)
	before, _ := bson.Marshal(map[string]any{"_id": strings.Repeat("a", 64), "text": text, "setup": text, "delivery": text, "language": "en", "category": "general", "safe": true, "source": "corpus", "license": "x"})
	after, _ := bson.Marshal(Joke{ID: strings.Repeat("a", 64), Text: text, Language: "en", Category: "general", Safe: true, Source: "corpus", License: "x", Attribution: "fixture"})
	t.Logf("joke record dual-shape before=%d bytes single-shape after=%d bytes saving=%d", len(before), len(after), len(before)-len(after))
	var decoded map[string]any
	_ = json.Unmarshal([]byte(`{"jokes":[]}`), &decoded)
	if len(after) >= len(before) {
		t.Fatal("single-shape record not smaller")
	}
}
