package dictionary

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/platform/diskcap"
)

// Store is the MongoDB-backed entry cache — one document per
// (word, language, source, part of speech), same shape of pattern as
// news.Store and movies.Store: FindOneAndReplace(Before) for atomic
// upsert-and-diff, indexed for the read paths lookup/related actually use.
type Store struct {
	coll *mongo.Collection
}

func NewStore(ctx context.Context, coll *mongo.Collection) (*Store, error) {
	// One compound index serves word+language and word+language+
	// source; the shorter duplicate index is gone (D2-P2-17).
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "word_key", Value: 1}, {Key: "language", Value: 1}, {Key: "source", Value: 1}}},
	}
	if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
		return nil, fmt.Errorf("dictionary store: create indexes: %w", err)
	}
	return &Store{coll: coll}, nil
}

// UpsertAll upserts every entry by ID and returns only the ones that are
// new or whose dictionary content changed (see Entry.contentEqual) — a
// revision bump or re-fetch with identical content is not reported as
// changed, so events.dictionary.updated only fires on real edits.
func (s *Store) UpsertAll(ctx context.Context, entries map[string]Entry) (map[string]Entry, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	if err := diskcap.CheckMongoCached(ctx, s.coll.Database(), diskcap.EstimateMapBytes(entries)); err != nil {
		return nil, err
	}
	changed := make(map[string]Entry, len(entries))
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, e := range entries {
		var before Entry
		err := s.coll.FindOneAndReplace(ctx, bson.M{"_id": id}, e, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = e
		case err != nil:
			// Return what was written so its event is not lost.
			return changed, fmt.Errorf("dictionary store: upsert: %w", err)
		case !before.contentEqual(e):
			changed[id] = e
		}
	}
	return changed, nil
}

// ByWord returns every stored entry for a normalized word key and language,
// across every part of speech. If source is non-empty, results are limited
// to that one provider.
func (s *Store) ByWord(ctx context.Context, wordKey, language, source string) ([]Entry, error) {
	q := bson.M{"word_key": wordKey, "language": language}
	if source != "" {
		q["source"] = source
	}
	cur, err := s.coll.Find(ctx, q, options.Find().SetSort(bson.D{{Key: "part_of_speech", Value: 1}}).SetLimit(50))
	if err != nil {
		return nil, fmt.Errorf("dictionary store: by word: %w", err)
	}
	defer cur.Close(ctx)
	var out []Entry
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("dictionary store: decode: %w", err)
	}
	for i := range out {
		out[i] = sanitizeEntry(out[i])
	}
	return out, nil
}

func nowUTC() time.Time { return time.Now().UTC() }
