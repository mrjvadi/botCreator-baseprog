package jokes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/elastic/go-elasticsearch/v8"

	"baseprog/internal/platform/diskcap"
)

// Store is the MongoDB-backed joke catalog — jokes' equivalent of news's
// article Store, on the same document-store rationale (see plan 005):
// jokes vary a little in shape (single vs. two-part) and gain new
// provider-specific fields over time, which fits a document store better
// than Redis's flat key-value model. Mongo is the source of truth for
// everything (Get/Random/Categories); Search is the one exception — it
// queries Elasticsearch instead (see elastic.go), a nil-safe optional
// dependency the same way currency's history Mongo collection is.
type Store struct {
	coll *mongo.Collection
	es   *elasticsearch.Client // nil disables Search (see newElasticsearchClient)
}

// NewStore ensures the indexes random/categories rely on: compound
// indexes on the fields every filter narrows by. es is best-effort and
// may be nil — see newElasticsearchClient.
func NewStore(ctx context.Context, coll *mongo.Collection, es *elasticsearch.Client) (*Store, error) {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "language", Value: 1}, {Key: "safe", Value: 1}}},
		{Keys: bson.D{{Key: "category", Value: 1}, {Key: "safe", Value: 1}}},
		{Keys: bson.D{{Key: "safe", Value: 1}}},
	}
	if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
		return nil, fmt.Errorf("jokes store: create indexes: %w", err)
	}
	return &Store{coll: coll, es: es}, nil
}

// UpsertAll upserts every joke by its content ID and returns only the ones
// that are new or whose content changed — same atomic
// FindOneAndReplace(...).Before pattern as news.Store.UpsertAll and
// movies.Store.UpsertAll.
func (s *Store) UpsertAll(ctx context.Context, jokes map[string]Joke) (map[string]Joke, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	if err := diskcap.CheckMongoCached(ctx, s.coll.Database(), diskcap.EstimateMapBytes(jokes)); err != nil {
		return nil, err
	}
	changed := make(map[string]Joke, len(jokes))
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, j := range jokes {
		var before Joke
		err := s.coll.FindOneAndReplace(ctx, bson.M{"_id": id}, j, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = j
		case err != nil:
			return nil, fmt.Errorf("jokes store: upsert %q: %w", id, err)
		case !equivalentJoke(before, j):
			changed[id] = j
		}
	}
	return changed, nil
}

// equivalentJoke ignores UpdatedAt so a re-fetch of unchanged content
// (which still bumps the timestamp) isn't reported as a change — the same
// trick movies.equivalentMovie uses for SourceFetchedAt/UpdatedAt.
func equivalentJoke(a, b Joke) bool {
	a.UpdatedAt, b.UpdatedAt = time.Time{}, time.Time{}
	return a == b
}

func (s *Store) Get(ctx context.Context, id string) (Joke, bool, error) {
	var j Joke
	err := s.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&j)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Joke{}, false, nil
	}
	if err != nil {
		return Joke{}, false, fmt.Errorf("jokes store: get %q: %w", id, err)
	}
	return j, true, nil
}

// matchStage builds the Mongo filter for Random/Categories. It never
// looks at f.Query — Query is a full-text search term, and full-text
// search is Elasticsearch's job (see Search below and elastic.go); Mongo
// no longer carries a text index for it.
func matchStage(f Filter) bson.M {
	q := bson.M{}
	if f.Language != "" {
		q["language"] = f.Language
	}
	if f.Category != "" {
		q["category"] = f.Category
	}
	if f.Safe != nil {
		q["safe"] = *f.Safe
	}
	return q
}

// Random returns up to n random jokes matching filter via a single
// $match+$sample aggregation — one round trip, no separate count+skip
// dance needed to pick a random offset.
func (s *Store) Random(ctx context.Context, f Filter, n int) ([]Joke, error) {
	if n <= 0 {
		n = 1
	}
	if n > 50 {
		n = 50
	}
	var pipeline mongo.Pipeline
	if q := matchStage(f); len(q) > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: q}})
	}
	pipeline = append(pipeline, bson.D{{Key: "$sample", Value: bson.M{"size": n}}})
	cur, err := s.coll.Aggregate(ctx, pipeline)
	if err != nil {
		return nil, fmt.Errorf("jokes store: random: %w", err)
	}
	defer cur.Close(ctx)
	out := []Joke{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("jokes store: random decode: %w", err)
	}
	return out, nil
}

// esSearchFields lists every field (plus the ".standard" sub-field
// alongside each Persian-analyzed one — see esIndexSettings) a
// multi_match query spreads across.
var esSearchFields = []string{"text", "text.standard", "setup", "setup.standard", "delivery", "delivery.standard"}

// esQueryBody builds the Elasticsearch request body for a Filter: a
// multi_match across text/setup/delivery when Query is set (match_all
// otherwise), filtered by language/category/safe as exact-match term
// filters. _source is turned off — Search only needs the matched IDs,
// then re-fetches the full record from Mongo (see hydrate).
func esQueryBody(f Filter) []byte {
	must := []map[string]any{{"match_all": map[string]any{}}}
	if q := strings.TrimSpace(f.Query); q != "" {
		must = []map[string]any{{
			"multi_match": map[string]any{"query": q, "fields": esSearchFields},
		}}
	}
	var filter []map[string]any
	if f.Language != "" {
		filter = append(filter, map[string]any{"term": map[string]any{"language": f.Language}})
	}
	if f.Category != "" {
		filter = append(filter, map[string]any{"term": map[string]any{"category": f.Category}})
	}
	if f.Safe != nil {
		filter = append(filter, map[string]any{"term": map[string]any{"safe": *f.Safe}})
	}
	boolQuery := map[string]any{"must": must}
	if len(filter) > 0 {
		boolQuery["filter"] = filter
	}
	body, _ := json.Marshal(map[string]any{
		"query":   map[string]any{"bool": boolQuery},
		"from":    f.Skip,
		"size":    f.Limit,
		"_source": false,
	})
	return body
}

// esSearchResponse is the subset of Elasticsearch's _search response this
// package needs: just the matched document IDs, in relevance order.
type esSearchResponse struct {
	Hits struct {
		Hits []struct {
			ID string `json:"_id"`
		} `json:"hits"`
	} `json:"hits"`
}

// Search queries Elasticsearch, not Mongo — per plan 009's search-backend
// decision, full-text `search` is Elasticsearch's job (see elastic.go),
// while Mongo stays authoritative for item/random/categories. It
// re-fetches the canonical records from Mongo by the IDs Elasticsearch
// returned, preserving Elasticsearch's relevance order (see hydrate). A
// nil/unavailable Elasticsearch client returns a plain (non-core) error —
// a 500 to callers, not a silent empty result — see newElasticsearchClient.
func (s *Store) Search(ctx context.Context, f Filter) ([]Joke, error) {
	if s.es == nil {
		return nil, fmt.Errorf("jokes store: search: elasticsearch is not configured")
	}
	if f.Limit <= 0 {
		f.Limit = 20
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	if f.Skip < 0 {
		f.Skip = 0
	}

	if f.Skip > 9800 {
		f.Skip = 9800
	}
	res, err := s.es.Search(
		s.es.Search.WithContext(ctx),
		s.es.Search.WithIndex(esIndexName),
		s.es.Search.WithBody(bytes.NewReader(esQueryBody(f))),
	)
	if err != nil {
		return nil, fmt.Errorf("jokes store: search: elasticsearch: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("jokes store: search: read elasticsearch response failed")
	}
	if len(body) > 2<<20 {
		return nil, fmt.Errorf("jokes store: search: elasticsearch response too large")
	}
	if res.IsError() {
		return nil, fmt.Errorf("jokes store: search: elasticsearch status %d", res.StatusCode)
	}

	var parsed esSearchResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("jokes store: search: decode elasticsearch response: %w", err)
	}
	if len(parsed.Hits.Hits) == 0 {
		return []Joke{}, nil
	}
	ids := make([]string, len(parsed.Hits.Hits))
	for i, h := range parsed.Hits.Hits {
		ids[i] = h.ID
	}
	return s.hydrate(ctx, ids, f)
}

// hydrate re-fetches the canonical Joke records for the given IDs from
// Mongo and reorders them to match — Mongo's $in doesn't preserve input
// order, so this restores Elasticsearch's relevance ranking after the
// fetch. IDs Elasticsearch has that Mongo doesn't (e.g. a brief window
// after a Mongo delete that hasn't been reflected in the index yet) are
// silently dropped rather than erroring the whole search.
func (s *Store) hydrate(ctx context.Context, ids []string, f Filter) ([]Joke, error) {
	cur, err := s.coll.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, fmt.Errorf("jokes store: search: fetch results: %w", err)
	}
	defer cur.Close(ctx)
	byID := make(map[string]Joke, len(ids))
	for cur.Next(ctx) {
		var j Joke
		if err := cur.Decode(&j); err != nil {
			return nil, fmt.Errorf("jokes store: search: decode result: %w", err)
		}
		byID[j.ID] = j
	}
	if err := cur.Err(); err != nil {
		return nil, fmt.Errorf("jokes store: search: iterate results: %w", err)
	}
	out := make([]Joke, 0, len(ids))
	for _, id := range ids {
		j, ok := byID[id]
		if !ok {
			continue
		}
		// Re-check the filter against the canonical Mongo record: a stale
		// or poisoned ES doc must not leak an unsafe or mismatched joke
		// (E2-P1-03).
		if f.Safe != nil && j.Safe != *f.Safe {
			continue
		}
		if f.Language != "" && j.Language != f.Language {
			continue
		}
		if f.Category != "" && j.Category != f.Category {
			continue
		}
		out = append(out, j)
	}
	return out, nil
}

// Categories returns the distinct, sorted category names currently in the
// store. safeOnly restricts to categories that have at least one safe
// joke — with safeOnly=false (only reachable when JOKES_ALLOW_UNSAFE=true
// and the caller explicitly opted out of the safety filter), unsafe-only
// categories (e.g. "dark") are included too.
func (s *Store) Categories(ctx context.Context, safeOnly bool) ([]string, error) {
	q := bson.M{}
	if safeOnly {
		q["safe"] = true
	}
	out := []string{}
	if err := s.coll.Distinct(ctx, "category", q).Decode(&out); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("jokes store: categories: %w", err)
	}
	sort.Strings(out)
	return out, nil
}

// DeleteIDs removes jokes from Mongo (corpus reconciliation / unsafe
// removal). Deleting shrinks disk, so no diskcap check is needed.
func (s *Store) DeleteIDs(ctx context.Context, ids []string) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res, err := s.coll.DeleteMany(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return 0, fmt.Errorf("jokes store: delete: %w", err)
	}
	return res.DeletedCount, nil
}

// CorpusIDs returns the ids currently stored from the local corpus, for
// reconciliation against the corpus file's current contents.
func (s *Store) CorpusIDs(ctx context.Context) (map[string]bool, error) {
	cur, err := s.coll.Find(ctx, bson.M{"source": "corpus"}, options.Find().SetProjection(bson.M{"_id": 1}))
	if err != nil {
		return nil, fmt.Errorf("jokes store: corpus ids: %w", err)
	}
	defer cur.Close(ctx)
	out := map[string]bool{}
	for cur.Next(ctx) {
		var doc struct {
			ID string `bson:"_id"`
		}
		if err := cur.Decode(&doc); err != nil {
			return nil, err
		}
		out[doc.ID] = true
	}
	return out, cur.Err()
}
