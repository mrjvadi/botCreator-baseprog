package jokes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"

	"github.com/elastic/go-elasticsearch/v8"
)

// esIndexName is the Elasticsearch index backing the `search` endpoint —
// separate from MongoDB (store.go), which stays the source of truth for
// item/random/categories. This index only carries what search actually
// matches/filters on (see esDoc); Store.Search re-fetches the canonical
// record from Mongo by ID once Elasticsearch tells it which IDs matched.
const esIndexName = "jokes"

// esIndexSettings creates the index with zero replicas — this is a
// single-node dev/local search backend (see docker-compose.yml), so a
// replica can never be assigned and would only ever leave the index
// health "yellow" for no benefit — and a mapping tuned for bilingual
// (Persian/English) full-text search: text/setup/delivery use
// Elasticsearch's built-in "persian" analyzer (Arabic-character
// normalization plus Persian stopwords, ships with core ES, no plugin
// required) with a ".standard"-analyzed sub-field alongside it, so a
// query still matches English/other-language content reasonably well.
// id/language/category/safe/source are exact-match keyword/boolean
// fields used as filters, never analyzed. Verified empirically against
// this repo's docker-compose Elasticsearch 8.15 instance (index create,
// "already exists" conflict shape, disk-based shard allocation behavior)
// before writing this file.
const esIndexSettings = `{
  "settings": {"number_of_replicas": 0},
  "mappings": {
    "properties": {
      "id":       {"type": "keyword"},
      "language": {"type": "keyword"},
      "category": {"type": "keyword"},
      "safe":     {"type": "boolean"},
      "text":     {"type": "text", "analyzer": "persian", "fields": {"standard": {"type": "text", "analyzer": "standard"}}},
      "setup":    {"type": "text", "analyzer": "persian", "fields": {"standard": {"type": "text", "analyzer": "standard"}}},
      "delivery": {"type": "text", "analyzer": "persian", "fields": {"standard": {"type": "text", "analyzer": "standard"}}}
    }
  }
}`

// esDoc is the subset of Joke fields indexed into Elasticsearch — only
// what `search` matches (text/setup/delivery) or filters by
// (language/category/safe/id). See esIndexName's doc comment for why the
// rest of Joke doesn't need to live in the index too.
type esDoc struct {
	ID       string `json:"id"`
	Text     string `json:"text,omitempty"`
	Setup    string `json:"setup,omitempty"`
	Delivery string `json:"delivery,omitempty"`
	Language string `json:"language"`
	Category string `json:"category"`
	Safe     bool   `json:"safe"`
}

// ensureJokesIndex is called from service.go's New() against the shared
// Elasticsearch client main.go injects (config.NewElasticsearchClient) —
// same "optional, non-essential dependency" pattern as currency's
// history collection: an unreachable/misconfigured Elasticsearch is
// logged, never fatal, and only Store.Search degrades (a clear error
// instead of a silent no-op) until it's reachable.

// ensureJokesIndex creates the index if it doesn't exist yet. Idempotent
// — safe to call on every startup; a concurrent create losing the race
// ("resource_already_exists_exception", the exact shape ES 8.15 returns,
// verified empirically) is treated as success, not an error.
func ensureJokesIndex(ctx context.Context, client *elasticsearch.Client) error {
	existsRes, err := client.Indices.Exists([]string{esIndexName}, client.Indices.Exists.WithContext(ctx))
	if err != nil {
		return fmt.Errorf("check index: %w", err)
	}
	defer existsRes.Body.Close()
	if existsRes.StatusCode == 200 {
		return nil
	}

	createRes, err := client.Indices.Create(esIndexName,
		client.Indices.Create.WithContext(ctx),
		client.Indices.Create.WithBody(strings.NewReader(esIndexSettings)),
	)
	if err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	defer createRes.Body.Close()
	if createRes.IsError() {
		body, _ := io.ReadAll(io.LimitReader(createRes.Body, 64<<10))
		if strings.Contains(string(body), "resource_already_exists_exception") {
			return nil
		}
		return fmt.Errorf("create index: elasticsearch status %d", createRes.StatusCode)
	}
	return nil
}

// indexJokes upserts jokes into Elasticsearch via the bulk API, keyed by
// their content ID (PUT semantics: re-indexing an unchanged joke is a
// harmless no-op write). Best-effort, mirroring currency's history
// recording: a nil client or an indexing failure is logged and never
// blocks or fails the sync cycle that already committed to Mongo —
// Elasticsearch is a secondary, search-only copy, never the source of
// truth (see esIndexName's doc comment).
func indexJokes(ctx context.Context, client *elasticsearch.Client, jokes map[string]Joke) {
	if client == nil || len(jokes) == 0 {
		return
	}
	var buf bytes.Buffer
	for id, j := range jokes {
		meta, err := json.Marshal(map[string]any{"index": map[string]string{"_index": esIndexName, "_id": id}})
		if err != nil {
			continue
		}
		doc, err := json.Marshal(esDoc{
			ID: j.ID, Text: j.Text, Setup: j.Setup, Delivery: j.Delivery,
			Language: j.Language, Category: j.Category, Safe: j.Safe,
		})
		if err != nil {
			continue
		}
		buf.Write(meta)
		buf.WriteByte('\n')
		buf.Write(doc)
		buf.WriteByte('\n')
	}

	res, err := client.Bulk(bytes.NewReader(buf.Bytes()), client.Bulk.WithContext(ctx), client.Bulk.WithIndex(esIndexName))
	if err != nil {
		log.Printf("jokes: elasticsearch bulk index: request failed")
		return
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if err != nil {
		log.Printf("jokes: elasticsearch bulk index: read response failed")
		return
	}
	if res.IsError() {
		log.Printf("jokes: elasticsearch bulk index failed: status %d", res.StatusCode)
		return
	}
	var parsed struct {
		Errors bool `json:"errors"`
	}
	if json.Unmarshal(body, &parsed) == nil && parsed.Errors {
		log.Printf("jokes: elasticsearch bulk index: some items failed")
	}
}

// deleteJokes removes ids from Elasticsearch (corpus reconciliation and
// unsafe removal, E2-P1-03). Best-effort like indexJokes; Mongo is the
// source of truth and hydrate re-checks the filter, so a stale ES doc
// can never leak a deleted or unsafe joke.
func deleteJokes(ctx context.Context, client *elasticsearch.Client, ids []string) {
	if client == nil || len(ids) == 0 {
		return
	}
	var buf bytes.Buffer
	for _, id := range ids {
		meta, err := json.Marshal(map[string]any{"delete": map[string]string{"_index": esIndexName, "_id": id}})
		if err != nil {
			continue
		}
		buf.Write(meta)
		buf.WriteByte('\n')
	}
	res, err := client.Bulk(bytes.NewReader(buf.Bytes()), client.Bulk.WithContext(ctx), client.Bulk.WithIndex(esIndexName))
	if err != nil {
		log.Printf("jokes: elasticsearch bulk delete: request failed")
		return
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	if res.IsError() {
		log.Printf("jokes: elasticsearch bulk delete failed: status %d", res.StatusCode)
	}
}
