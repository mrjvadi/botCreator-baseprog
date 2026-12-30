package news

import (
	"context"
	"errors"
	"fmt"
	"strings"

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
	}
	if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
		return nil, fmt.Errorf("news store: create indexes: %w", err)
	}
	return &Store{coll: coll}, nil
}

// UpsertAll upserts every article by ID and returns only the ones that
// are new or whose content changed. Each upsert uses FindOneAndReplace
// with ReturnDocument(Before) — atomic: the previous document and the
// replace happen in one round trip, so there's no separate "read old,
// compare, write new" race window (the same principle currency's Redis
// store enforces via a Lua script; Mongo just has a native single-document
// primitive for it, no scripting needed).
func (s *Store) UpsertAll(ctx context.Context, articles map[string]Article) (map[string]Article, error) {
	changed := make(map[string]Article, len(articles))
	opts := options.FindOneAndReplace().
		SetUpsert(true).
		SetReturnDocument(options.Before)

	for id, a := range articles {
		var before Article
		err := s.coll.FindOneAndReplace(ctx, bson.M{"_id": id}, a, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = a // new document
		case err != nil:
			return nil, fmt.Errorf("news store: upsert %q: %w", id, err)
		case before != a:
			changed[id] = a // existing document, content differs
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
	return a, true, nil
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
		if *filter.HasContent {
			q["content_text"] = bson.M{"$exists": true, "$ne": ""}
		} else {
			q["$or"] = []bson.M{{"content_text": bson.M{"$exists": false}}, {"content_text": ""}}
		}
	}
	date := bson.M{}
	if filter.From != "" {
		date["$gte"] = filter.From
	}
	if filter.To != "" {
		date["$lte"] = filter.To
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
