package jokes

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elastic/go-elasticsearch/v8"
)

// newFakeESClient points an *elasticsearch.Client at an httptest.Server —
// every ES-touching unit test in this file uses one instead of a live
// Elasticsearch, per plan 009's testing requirement.
func newFakeESClient(t *testing.T, handler http.HandlerFunc) *elasticsearch.Client {
	t.Helper()
	// The go-elasticsearch client refuses to talk to a server that doesn't
	// identify itself as Elasticsearch via this header (its "product
	// check") — verified empirically (real ES sends it on every
	// response), so every fake response needs it too.
	wrapped := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Elastic-Product", "Elasticsearch")
		handler(w, r)
	}
	server := httptest.NewServer(http.HandlerFunc(wrapped))
	t.Cleanup(server.Close)
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{server.URL}})
	if err != nil {
		t.Fatalf("elasticsearch.NewClient: %v", err)
	}
	return client
}

// captureLog redirects the shared log package's output for the duration
// of the test and returns a function that yields what was logged — used
// to verify indexJokes/ensureJokesIndex actually log on best-effort
// failure paths instead of silently swallowing them.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	orig := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(orig) })
	return buf.String
}

// --- ensureJokesIndex -------------------------------------------------

func TestEnsureJokesIndexSkipsCreateWhenAlreadyExists(t *testing.T) {
	created := false
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead && r.URL.Path == "/"+esIndexName:
			w.WriteHeader(http.StatusOK)
		case r.Method == http.MethodPut && r.URL.Path == "/"+esIndexName:
			created = true
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})
	if err := ensureJokesIndex(context.Background(), client); err != nil {
		t.Fatalf("ensureJokesIndex: %v", err)
	}
	if created {
		t.Fatal("expected no create call when the index already exists")
	}
}

func TestEnsureJokesIndexCreatesWithPersianMappingWhenMissing(t *testing.T) {
	var createBody []byte
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead && r.URL.Path == "/"+esIndexName:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut && r.URL.Path == "/"+esIndexName:
			createBody, _ = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
			// Real ES 8.15 shape, verified empirically against this
			// repo's docker-compose instance.
			w.Write([]byte(`{"acknowledged":true,"shards_acknowledged":true,"index":"jokes"}`))
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})
	if err := ensureJokesIndex(context.Background(), client); err != nil {
		t.Fatalf("ensureJokesIndex: %v", err)
	}
	if !strings.Contains(string(createBody), `"analyzer": "persian"`) {
		t.Fatalf("expected the create body to request the persian analyzer, got %s", createBody)
	}
	if !strings.Contains(string(createBody), `"number_of_replicas": 0`) {
		t.Fatalf("expected zero replicas (single-node backend), got %s", createBody)
	}
}

func TestEnsureJokesIndexTreatsConcurrentCreateRaceAsSuccess(t *testing.T) {
	// Real shape returned by ES 8.15 when two callers race to create the
	// same index — verified empirically against this repo's
	// docker-compose instance (see elastic.go's doc comment).
	const alreadyExists = `{"error":{"root_cause":[{"type":"resource_already_exists_exception","reason":"index [jokes/xyz] already exists","index_uuid":"xyz","index":"jokes"}],"type":"resource_already_exists_exception","reason":"index [jokes/xyz] already exists","index_uuid":"xyz","index":"jokes"},"status":400}`
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(alreadyExists))
		}
	})
	if err := ensureJokesIndex(context.Background(), client); err != nil {
		t.Fatalf("expected a concurrent-create race to be treated as success, got %v", err)
	}
}

func TestEnsureJokesIndexReturnsErrorOnOtherFailures(t *testing.T) {
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodHead:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodPut:
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"error":{"type":"cluster_block_exception","reason":"blocked"},"status":500}`))
		}
	})
	if err := ensureJokesIndex(context.Background(), client); err == nil {
		t.Fatal("expected an error for a non-'already exists' failure")
	}
}

// --- indexJokes ---------------------------------------------------------

func TestIndexJokesNoopsOnNilClientOrEmptyMap(t *testing.T) {
	// No server at all — a request here would panic on a nil transport, so
	// this only passes if indexJokes truly returns early.
	indexJokes(context.Background(), nil, map[string]Joke{"1": {ID: "1"}})

	called := false
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) { called = true })
	indexJokes(context.Background(), client, map[string]Joke{})
	if called {
		t.Fatal("expected no request for an empty joke map")
	}
}

func TestIndexJokesSendsBulkNDJSONWithActionAndDocPerJoke(t *testing.T) {
	var body []byte
	var contentType string
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+esIndexName+"/_bulk" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		contentType = r.Header.Get("Content-Type")
		body, _ = io.ReadAll(r.Body)
		w.Write([]byte(`{"took":1,"errors":false,"items":[{"index":{"_index":"jokes","_id":"1","status":200}}]}`))
	})

	jokes := map[string]Joke{
		"1": {ID: "1", Text: "Fixture joke text.", Language: "en", Category: "pun", Safe: true, Source: "fixture", License: "fixture"},
	}
	indexJokes(context.Background(), client, jokes)

	if !strings.Contains(contentType, "ndjson") && !strings.Contains(contentType, "json") {
		t.Fatalf("expected an ndjson/json content type, got %q", contentType)
	}
	lines := strings.Split(strings.TrimRight(string(body), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected one action line + one doc line, got %d: %s", len(lines), body)
	}
	var action map[string]map[string]string
	if err := json.Unmarshal([]byte(lines[0]), &action); err != nil {
		t.Fatalf("action line: %v", err)
	}
	if action["index"]["_index"] != esIndexName || action["index"]["_id"] != "1" {
		t.Fatalf("unexpected action line: %s", lines[0])
	}
	var doc esDoc
	if err := json.Unmarshal([]byte(lines[1]), &doc); err != nil {
		t.Fatalf("doc line: %v", err)
	}
	if doc.ID != "1" || doc.Text != "Fixture joke text." || doc.Language != "en" || doc.Category != "pun" || !doc.Safe {
		t.Fatalf("unexpected indexed document: %+v", doc)
	}
}

func TestIndexJokesLogsAndDoesNotPanicOnServerError(t *testing.T) {
	getLog := captureLog(t)
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"boom"}`))
	})
	indexJokes(context.Background(), client, map[string]Joke{"1": {ID: "1", Text: "x", Language: "en", Category: "pun", Safe: true}})
	if !strings.Contains(getLog(), "bulk index") {
		t.Fatalf("expected the bulk failure to be logged, got: %q", getLog())
	}
}

func TestIndexJokesLogsPerItemFailuresWithoutFailingTheCycle(t *testing.T) {
	getLog := captureLog(t)
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		// Real ES bulk response shape when "errors" is true: some items
		// succeed, some fail — the call itself is still HTTP 200.
		w.Write([]byte(`{"took":1,"errors":true,"items":[{"index":{"_index":"jokes","_id":"1","status":400,"error":{"type":"mapper_parsing_exception","reason":"fixture"}}}]}`))
	})
	indexJokes(context.Background(), client, map[string]Joke{"1": {ID: "1", Text: "x", Language: "en", Category: "pun", Safe: true}})
	if !strings.Contains(getLog(), "some items failed") {
		t.Fatalf("expected per-item bulk failures to be logged, got: %q", getLog())
	}
}

// --- esQueryBody ---------------------------------------------------------

func TestEsQueryBodyBuildsMultiMatchAndFilters(t *testing.T) {
	trueVal := true
	body := esQueryBody(Filter{Query: "چیستان", Language: "fa", Category: "general", Safe: &trueVal, Limit: 20, Skip: 5})
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("esQueryBody produced invalid JSON: %v", err)
	}
	if decoded["from"].(float64) != 5 || decoded["size"].(float64) != 20 {
		t.Fatalf("unexpected pagination: %v", decoded)
	}
	boolQ := decoded["query"].(map[string]any)["bool"].(map[string]any)
	must := boolQ["must"].([]any)[0].(map[string]any)
	mm := must["multi_match"].(map[string]any)
	if mm["query"] != "چیستان" {
		t.Fatalf("expected the query text in multi_match, got %v", mm)
	}
	filters := boolQ["filter"].([]any)
	if len(filters) != 3 {
		t.Fatalf("expected language+category+safe filters, got %d: %v", len(filters), filters)
	}
}

func TestEsQueryBodyMatchesAllWhenQueryEmpty(t *testing.T) {
	body := esQueryBody(Filter{Limit: 10})
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	boolQ := decoded["query"].(map[string]any)["bool"].(map[string]any)
	must := boolQ["must"].([]any)[0].(map[string]any)
	if _, ok := must["match_all"]; !ok {
		t.Fatalf("expected match_all with no query text, got %v", must)
	}
	if _, ok := boolQ["filter"]; ok {
		t.Fatalf("expected no filter clause with no filters set, got %v", boolQ)
	}
}

// --- Store.Search (fake Elasticsearch + real Mongo hydrate) -------------

// fakeESDoc is what the fake search server matches requests against — a
// stand-in for what would actually be sitting in the "jokes" ES index.
type fakeESDoc struct {
	ID, Text, Setup, Delivery, Language, Category string
	Safe                                          bool
}

// newFakeESSearchClient serves /jokes/_search by actually interpreting
// the bool query's must/filter clauses against docs — enough to exercise
// Store.Search's request-building and response-parsing without a live
// Elasticsearch (real ranking/analysis is covered by the integration test
// below, against the real thing).
func newFakeESSearchClient(t *testing.T, docs []fakeESDoc) *elasticsearch.Client {
	t.Helper()
	return newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/_search") {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		var req struct {
			Query struct {
				Bool struct {
					Must []struct {
						MultiMatch *struct {
							Query string `json:"query"`
						} `json:"multi_match"`
					} `json:"must"`
					Filter []struct {
						Term map[string]json.RawMessage `json:"term"`
					} `json:"filter"`
				} `json:"bool"`
			} `json:"query"`
		}
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &req); err != nil {
			t.Fatalf("decode search request: %v", err)
		}
		var textQuery string
		for _, m := range req.Query.Bool.Must {
			if m.MultiMatch != nil {
				textQuery = strings.ToLower(m.MultiMatch.Query)
			}
		}

		type hit struct {
			ID string `json:"_id"`
		}
		var hits []hit
		for _, d := range docs {
			ok := true
			for _, f := range req.Query.Bool.Filter {
				for field, raw := range f.Term {
					switch field {
					case "language":
						var v string
						json.Unmarshal(raw, &v)
						ok = ok && d.Language == v
					case "category":
						var v string
						json.Unmarshal(raw, &v)
						ok = ok && d.Category == v
					case "safe":
						var v bool
						json.Unmarshal(raw, &v)
						ok = ok && d.Safe == v
					}
				}
			}
			if ok && textQuery != "" {
				hay := strings.ToLower(d.Text + " " + d.Setup + " " + d.Delivery)
				ok = strings.Contains(hay, textQuery)
			}
			if ok {
				hits = append(hits, hit{ID: d.ID})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"hits": map[string]any{"hits": hits}})
	})
}

func TestStoreSearchFiltersByLanguageCategoryAndSafetyViaElasticsearch(t *testing.T) {
	fakeDocs := []fakeESDoc{
		{ID: "en-safe-pun", Text: "A safe English pun fixture.", Language: "en", Category: "pun", Safe: true},
		{ID: "en-safe-tech", Text: "A safe English tech joke fixture.", Language: "en", Category: "tech", Safe: true},
		{ID: "en-unsafe-dark", Text: "An unsafe placeholder fixture, not real offensive content.", Language: "en", Category: "dark", Safe: false},
		{ID: "fa-safe-general", Text: "این یک جوک نمونه‌ی فارسی و امن است.", Language: "fa", Category: "general", Safe: true},
	}
	es := newFakeESSearchClient(t, fakeDocs)
	s := newTestStoreWithES(t, es)
	seedJokes(t, s) // Mongo needs the same IDs so Search can hydrate them
	ctx := context.Background()

	trueVal := true
	got, err := s.Search(ctx, Filter{Language: "en", Safe: &trueVal, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 safe English jokes, got %d: %+v", len(got), got)
	}
	for _, j := range got {
		if !j.Safe || j.Language != "en" {
			t.Fatalf("leaked unsafe or wrong-language joke: %+v", j)
		}
	}

	got, err = s.Search(ctx, Filter{Language: "fa", Safe: &trueVal, Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != "fa-safe-general" {
		t.Fatalf("Persian filter=%+v err=%v", got, err)
	}

	// No safe filter (nil) — only reachable in service.go when unsafe
	// access is explicitly allowed — returns everything, including unsafe.
	got, err = s.Search(ctx, Filter{Category: "dark", Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != "en-unsafe-dark" {
		t.Fatalf("unrestricted dark-category search=%+v err=%v", got, err)
	}
}

func TestStoreSearchMatchesFreeTextQueryAndHydratesFullRecordFromMongo(t *testing.T) {
	fakeDocs := []fakeESDoc{
		{ID: "1", Text: "Why did the chicken cross the road", Language: "en", Category: "general", Safe: true},
		{ID: "2", Text: "A completely unrelated fixture joke", Language: "en", Category: "general", Safe: true},
	}
	es := newFakeESSearchClient(t, fakeDocs)
	s := newTestStoreWithES(t, es)
	ctx := context.Background()
	jokes := map[string]Joke{
		"1": {ID: "1", Text: "Why did the chicken cross the road", Language: "en", Category: "general", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
		"2": {ID: "2", Text: "A completely unrelated fixture joke", Language: "en", Category: "general", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()},
	}
	if _, err := s.UpsertAll(ctx, jokes); err != nil {
		t.Fatal(err)
	}

	trueVal := true
	got, err := s.Search(ctx, Filter{Query: "chicken", Safe: &trueVal, Limit: 10})
	if err != nil || len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("text search=%+v err=%v", got, err)
	}
	// hydrate() must return the *full* canonical Mongo record, not just
	// the id/safety fields Elasticsearch matched on.
	if got[0].Source != "fixture" || got[0].License != "fixture" {
		t.Fatalf("expected the full Mongo record to be hydrated, got %+v", got[0])
	}
}

func TestStoreSearchDropsIDsElasticsearchHasThatMongoDoesnt(t *testing.T) {
	// A stale/orphaned ES entry (e.g. a joke deleted from Mongo but not
	// yet reflected in the index) must not surface a zero-value Joke.
	es := newFakeESSearchClient(t, []fakeESDoc{{ID: "ghost", Language: "en", Category: "pun", Safe: true}})
	s := newTestStoreWithES(t, es)
	got, err := s.Search(context.Background(), Filter{Language: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected the orphaned ES id to be dropped, got %+v", got)
	}
}

func TestStoreSearchReturnsClearErrorWhenElasticsearchNotConfigured(t *testing.T) {
	s := newTestStore(t) // es == nil
	if _, err := s.Search(context.Background(), Filter{}); err == nil {
		t.Fatal("expected an error when elasticsearch isn't configured")
	}
}

func TestStoreSearchReturnsErrorOnElasticsearchFailureResponse(t *testing.T) {
	client := newFakeESClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"boom"}`))
	})
	s := newTestStoreWithES(t, client)
	if _, err := s.Search(context.Background(), Filter{}); err == nil {
		t.Fatal("expected an error when elasticsearch returns a failure response")
	}
}

// --- real Elasticsearch integration test ---------------------------------

// testElasticsearchClient connects to this repo's docker-compose
// Elasticsearch (port 9250 by default, override with ELASTICSEARCH_TEST_URL)
// and skips the test if it's unreachable — same pattern as
// store_test.go's testMongoClient / news's store_test.go.
func testElasticsearchClient(t *testing.T) *elasticsearch.Client {
	t.Helper()
	// CI gate (E2-P2-07): with REQUIRE_ELASTICSEARCH=1 a skip is a
	// failure, never green.
	require := os.Getenv("REQUIRE_ELASTICSEARCH") == "1"
	skipf := func(format string, args ...any) {
		if require {
			t.Fatalf("REQUIRE_ELASTICSEARCH=1 but "+format, args...)
		}
		t.Skipf(format, args...)
	}
	url := os.Getenv("ELASTICSEARCH_TEST_URL")
	if url == "" {
		url = "http://127.0.0.1:9250"
	}
	client, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{url}})
	if err != nil {
		skipf("elasticsearch client: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	res, err := client.Info(client.Info.WithContext(ctx))
	if err != nil {
		skipf("elasticsearch not reachable at %q (start this repo's docker-compose, or set ELASTICSEARCH_TEST_URL): %v", url, err)
	}
	defer res.Body.Close()
	if res.IsError() {
		skipf("elasticsearch not reachable at %q: unexpected status %d", url, res.StatusCode)
	}

	// A shared dev Elasticsearch can be in a state where cluster health
	// is red (e.g. disk watermark exhausted, unassigned shards) even
	// though it answers plain requests — indexing/search would hang
	// until the request context times out rather than fail fast, so
	// treat that the same as "unreachable" for this test's purposes.
	healthCtx, healthCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer healthCancel()
	healthRes, err := client.Cluster.Health(client.Cluster.Health.WithContext(healthCtx))
	if err == nil {
		defer healthRes.Body.Close()
		var health struct {
			Status string `json:"status"`
		}
		if json.NewDecoder(healthRes.Body).Decode(&health) == nil && health.Status == "red" {
			skipf("elasticsearch cluster health is red at %q (e.g. disk watermark exhausted)", url)
		}
	}
	return client
}

func TestElasticsearchIntegration_EnsureIndexBulkIndexAndSearchRoundTrip(t *testing.T) {
	client := testElasticsearchClient(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := ensureJokesIndex(ctx, client); err != nil {
		t.Fatalf("ensureJokesIndex against real elasticsearch: %v", err)
	}

	id := "integration-test-" + contentID("en", "Integration test fixture joke for plan 009.")
	joke := Joke{ID: id, Text: "Integration test fixture joke for plan 009.", Language: "en", Category: "integration-test", Safe: true, Source: "fixture", License: "fixture", UpdatedAt: time.Now()}
	t.Cleanup(func() {
		delCtx, delCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer delCancel()
		client.Delete(esIndexName, id, client.Delete.WithContext(delCtx))
	})

	indexJokes(ctx, client, map[string]Joke{id: joke})

	// Elasticsearch indexing is near-real-time, not immediately
	// consistent — refresh the index explicitly so the search below sees
	// the document without an arbitrary sleep/poll.
	if res, err := client.Indices.Refresh(client.Indices.Refresh.WithContext(ctx), client.Indices.Refresh.WithIndex(esIndexName)); err != nil {
		t.Fatalf("refresh index: %v", err)
	} else {
		res.Body.Close()
	}

	trueVal := true
	res, err := client.Search(
		client.Search.WithContext(ctx),
		client.Search.WithIndex(esIndexName),
		client.Search.WithBody(bytes.NewReader(esQueryBody(Filter{Query: "Integration test fixture", Category: "integration-test", Safe: &trueVal, Limit: 10}))),
	)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.IsError() {
		t.Fatalf("search failed: %s", body)
	}
	var parsed esSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("decode search response: %v", err)
	}
	found := false
	for _, h := range parsed.Hits.Hits {
		if h.ID == id {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected to find indexed document %q in real elasticsearch search results, got %+v", id, parsed)
	}
}
