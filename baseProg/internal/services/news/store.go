package news

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"baseprog/internal/platform/diskcap"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// Store is the MongoDB-backed article cache — news's equivalent of
// currency's Redis-backed Store, but on a document store instead of a
// key-value one, since articles vary in shape more than currency quotes
// do (see plans/005 for the reasoning).
type Store struct {
	coll *mongo.Collection
}

// NewStore returns a Store and ensures the unique index on _id that
// UpsertAll's upsert-by-ID relies on (Mongo already indexes _id by
// default, so this is mostly documentation of that assumption — but
// calling it out here means a future change to the ID field doesn't
// silently lose the guarantee).
func NewStore(ctx context.Context, coll *mongo.Collection) (*Store, error) {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "title", Value: "text"}, {Key: "publisher", Value: "text"}, {Key: "summary", Value: "text"}, {Key: "content_text", Value: "text"}}, Options: options.Index().SetName("article_text").SetDefaultLanguage("none").SetLanguageOverride("text_index_language")},
		{Keys: bson.D{{Key: "published_at", Value: -1}}},
		{Keys: bson.D{{Key: "language", Value: 1}, {Key: "published_at", Value: -1}}},
		{Keys: bson.D{{Key: "country", Value: 1}, {Key: "published_at", Value: -1}}},
		{Keys: bson.D{{Key: "canonical_url", Value: 1}}, Options: options.Index().SetUnique(true).SetPartialFilterExpression(bson.M{"canonical_url": bson.M{"$gt": ""}})},
		// Equality filters get real indexes; the text index cannot
		// serve publisher/status equality (D2-P2-17).
		{Keys: bson.D{{Key: "publisher", Value: 1}, {Key: "published_at", Value: -1}}},
		{Keys: bson.D{{Key: "extraction_status", Value: 1}, {Key: "published_at", Value: -1}}},
	}
	if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
		return nil, fmt.Errorf("news store: create indexes: %w", err)
	}
	return &Store{coll: coll}, nil
}

// meaningfulEqual compares the fields a consumer can observe. Bookkeeping
// timestamps (DiscoveredAt/FetchedAt) and the derived ContentHTML are
// excluded, so an unchanged article is not replaced or re-published every
// cycle (D2-P1-02 / D2-P2-17).
func meaningfulEqual(a, b Article) bool {
	a.DiscoveredAt, a.FetchedAt, a.ContentHTML, a.ExtractionError = b.DiscoveredAt, b.FetchedAt, b.ContentHTML, b.ExtractionError
	return a == b
}

// UpsertAll writes new/changed articles in bulk chunks and returns only
// those. Existing documents are read once per chunk ($in), compared on
// meaningful content, and only differences are bulk-replaced; unchanged
// articles cost no write and produce no event. DiscoveredAt keeps the
// first-seen time. On a partial bulk failure the articles already
// written are still returned with the error, so the caller can publish
// them instead of losing the change forever (D2-P1-07, news side).
// Every article passes enforceLicense before storage (NEWS-22).
func (s *Store) UpsertAll(ctx context.Context, articles map[string]Article) (map[string]Article, error) {
	changed := make(map[string]Article, len(articles))
	ids := make([]string, 0, len(articles))
	clean := make(map[string]Article, len(articles))
	for id, a := range articles {
		a = enforceLicense(a)
		a.ContentHTML = ""
		clean[id] = a
		ids = append(ids, id)
	}
	const chunk = 200
	for start := 0; start < len(ids); start += chunk {
		end := min(start+chunk, len(ids))
		batch := ids[start:end]
		cur, err := s.coll.Find(ctx, bson.M{"_id": bson.M{"$in": batch}})
		if err != nil {
			return changed, fmt.Errorf("news store: read existing: %w", err)
		}
		existing := make(map[string]Article, len(batch))
		var docs []Article
		if err := cur.All(ctx, &docs); err != nil {
			return changed, fmt.Errorf("news store: decode existing: %w", err)
		}
		for _, d := range docs {
			existing[d.ID] = d
		}
		var models []mongo.WriteModel
		var pending []Article
		for _, id := range batch {
			a := clean[id]
			if before, ok := existing[id]; ok {
				a.DiscoveredAt = before.DiscoveredAt
				if meaningfulEqual(before, a) {
					continue
				}
			}
			models = append(models, mongo.NewReplaceOneModel().SetFilter(bson.M{"_id": id}).SetReplacement(a).SetUpsert(true))
			pending = append(pending, a)
		}
		if len(models) == 0 {
			continue
		}
		// LAW-BASEPROG-DISK-01: reject the batch before writing when
		// it would cross the 2 GB per-service disk cap.
		var incoming int64
		for _, a := range pending {
			if raw, err := bson.Marshal(a); err == nil {
				incoming += int64(len(raw)) + 512
			} else {
				incoming += int64(len(a.Title)+len(a.Summary)+len(a.ContentText)) + 1024
			}
		}
		if err := diskcap.CheckMongo(ctx, s.coll.Database(), incoming); err != nil {
			return changed, fmt.Errorf("news store: %w", err)
		}
		if _, err := s.coll.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false)); err != nil {
			return changed, fmt.Errorf("news store: bulk upsert: %w", err)
		}
		for _, a := range pending {
			changed[a.ID] = a
		}
	}
	return changed, nil
}

func (s *Store) Get(ctx context.Context, id string) (Article, bool, error) {
	var a Article
	err := s.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&a)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Article{}, false, nil
	}
	if err != nil {
		return Article{}, false, fmt.Errorf("news store: get %q: %w", id, err)
	}
	return enforceLicense(a), true, nil
}

// All returns up to limit articles, newest first. limit <= 0 defaults to
// 100, to avoid an unbounded response as the collection grows.
func (s *Store) All(ctx context.Context, limit int) ([]Article, error) {
	if limit <= 0 {
		limit = 100
	}
	opts := options.Find().SetSort(bson.D{{Key: "published_at", Value: -1}}).SetLimit(int64(limit))
	cur, err := s.coll.Find(ctx, bson.M{}, opts)
	if err != nil {
		return nil, fmt.Errorf("news store: all: %w", err)
	}
	defer cur.Close(ctx)
	var out []Article
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("news store: decode: %w", err)
	}
	for i := range out {
		out[i] = enforceLicense(out[i])
	}
	return out, nil
}

// Summaries returns metadata only, intentionally excluding full article text/HTML.
func (s *Store) Summaries(ctx context.Context, filter SearchFilter) ([]ArticleSummary, error) {
	if filter.Limit <= 0 {
		filter.Limit = 100
	}
	if filter.Limit > 200 {
		filter.Limit = 200
	}
	if filter.Skip > 10000 {
		filter.Skip = 10000
	}
	if r := []rune(filter.Query); len(r) > 200 {
		filter.Query = string(r[:200])
	}
	q := bson.M{}
	if strings.TrimSpace(filter.Query) != "" {
		q["$text"] = bson.M{"$search": strings.TrimSpace(filter.Query)}
	}
	if filter.Language != "" {
		q["language"] = filter.Language
	}
	if filter.Country != "" {
		q["country"] = filter.Country
	}
	if filter.Publisher != "" {
		q["publisher"] = filter.Publisher
	}
	if filter.Status != "" {
		q["extraction_status"] = filter.Status
	}
	if filter.HasContent != nil {
		// Only licensed content counts: legacy ungranted full text in
		// the store must not leak its existence through this filter.
		granted := bson.A{LicensePublisherPolicy, LicenseLicensedAccountTerms}
		if *filter.HasContent {
			q["content_text"] = bson.M{"$exists": true, "$ne": ""}
			q["full_text_allowed"] = true
			q["license_mode"] = bson.M{"$in": granted}
		} else {
			q["$or"] = []bson.M{
				{"content_text": bson.M{"$exists": false}}, {"content_text": ""},
				{"full_text_allowed": bson.M{"$ne": true}},
				{"license_mode": bson.M{"$nin": granted}},
			}
		}
	}
	date := bson.M{}
	if filter.From != "" {
		date["$gte"] = filter.From
	}
	if filter.To != "" {
		to := filter.To
		if len(to) == len("2006-01-02") {
			to += " 23:59:59" // date-only `to` includes that whole day
		}
		date["$lte"] = to
	}
	if len(date) > 0 {
		q["published_at"] = date
	}
	proj := bson.M{"content_text": 0, "content_html": 0, "extraction_error": 0}
	opts := options.Find().SetSort(bson.D{{Key: "published_at", Value: -1}}).SetSkip(int64(maxInt(filter.Skip, 0))).SetLimit(int64(filter.Limit)).SetProjection(proj)
	cur, err := s.coll.Find(ctx, q, opts)
	if err != nil {
		return nil, fmt.Errorf("news store: search: %w", err)
	}
	defer cur.Close(ctx)
	var out []ArticleSummary
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("news store: search decode: %w", err)
	}
	for i := range out {
		out[i] = enforceSummary(out[i])
	}
	return out, nil
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func (s *Store) Search(ctx context.Context, filter SearchFilter) ([]ArticleSummary, error) {
	return s.Summaries(ctx, filter)
}
