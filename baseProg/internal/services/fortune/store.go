package fortune

import (
	"context"
	"errors"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/platform/diskcap"
)

// Store is the MongoDB-backed Hafez corpus — fortune's equivalent of
// news's article Store, on the same document-per-record pattern.
type Store struct {
	coll *mongo.Collection
}

func NewStore(ctx context.Context, coll *mongo.Collection) (*Store, error) {
	models := []mongo.IndexModel{
		{Keys: bson.D{{Key: "poem_id", Value: 1}}, Options: options.Index().SetUnique(true)},
		{Keys: bson.D{{Key: "order", Value: 1}}, Options: options.Index().SetUnique(true)},
	}
	if _, err := coll.Indexes().CreateMany(ctx, models); err != nil {
		return nil, fmt.Errorf("fortune store: create indexes: %w", err)
	}
	return &Store{coll: coll}, nil
}

// UpsertAll upserts every ghazal by ID and returns only the ones that
// are new or whose canonical content changed. Verses is a slice, so
// Go's `!=` can't compare two Fortune values directly (see news/movies,
// which compare whole structs) — ContentHash is the canonical stand-in
// (plans/010 step 1), computed once per record in ganjoor.go and
// compared here. Each upsert is an atomic FindOneAndReplace(Before), the
// same single-round-trip pattern news/movies use to avoid a separate
// read-compare-write race window.
func (s *Store) UpsertAll(ctx context.Context, items map[string]Fortune) (map[string]Fortune, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	if err := diskcap.CheckMongoCached(ctx, s.coll.Database(), diskcap.EstimateMapBytes(items)); err != nil {
		return nil, err
	}
	changed := make(map[string]Fortune, len(items))
	beforeOrders := map[string]int{}
	if cur, err := s.coll.Find(ctx, bson.M{}, options.Find().SetProjection(bson.M{"_id": 1, "order": 1})); err == nil {
		for cur.Next(ctx) {
			var doc struct {
				ID    string `bson:"_id"`
				Order int    `bson:"order"`
			}
			if cur.Decode(&doc) == nil {
				beforeOrders[doc.ID] = doc.Order
			}
		}
		cur.Close(ctx)
	}
	// Two-phase order: move every existing record to a temporary
	// negative order first, so a divan reorder cannot hit the unique
	// order index mid-sync (E2-P1-04).
	for id, f := range items {
		if _, err := s.coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"order": -f.Order}}); err != nil {
			return changed, fmt.Errorf("fortune store: temp order %q: %w", id, err)
		}
	}
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, f := range items {
		var before Fortune
		err := s.coll.FindOneAndReplace(ctx, bson.M{"_id": id}, f, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = f
		case err != nil:
			return changed, fmt.Errorf("fortune store: upsert %q: %w", id, err)
		case before.ContentHash != f.ContentHash || beforeOrders[id] != f.Order ||
			before.SourceURL != f.SourceURL || before.License != f.License || before.Source != f.Source:
			changed[id] = f
		}
	}
	// Complete-corpus reconciliation: ghazals removed upstream do not
	// stay in the catalog forever.
	ids := make([]string, 0, len(items))
	for id := range items {
		ids = append(ids, id)
	}
	if _, err := s.coll.DeleteMany(ctx, bson.M{"_id": bson.M{"$nin": ids}}); err != nil {
		return changed, fmt.Errorf("fortune store: delete stale: %w", err)
	}
	return changed, nil
}

func (s *Store) Get(ctx context.Context, id string) (Fortune, bool, error) {
	var f Fortune
	err := s.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&f)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Fortune{}, false, nil
	}
	if err != nil {
		return Fortune{}, false, fmt.Errorf("fortune store: get %q: %w", id, err)
	}
	return f, true, nil
}

func (s *Store) Count(ctx context.Context) (int64, error) {
	n, err := s.coll.CountDocuments(ctx, bson.M{})
	if err != nil {
		return 0, fmt.Errorf("fortune store: count: %w", err)
	}
	return n, nil
}

// All returns the full corpus ordered by Ganjoor's own divan ordering
// (Order ascending). The corpus is small (a few hundred ghazals) and
// changes rarely, so callers cache this rather than calling it per
// selection — see service.go's corpus().
func (s *Store) All(ctx context.Context) ([]Fortune, error) {
	cur, err := s.coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "order", Value: 1}}))
	if err != nil {
		return nil, fmt.Errorf("fortune store: all: %w", err)
	}
	defer cur.Close(ctx)
	var out []Fortune
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("fortune store: decode: %w", err)
	}
	return out, nil
}
