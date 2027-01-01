package fortune

import (
	"context"
	"errors"
	"fmt"
	"sort"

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

// UpsertAll upserts every ghazal by ID, deletes ghazals removed
// upstream, and returns the new/changed ghazals plus the deleted IDs.
// Deletion is a change (E2-P1-04): the caller invalidates the corpus
// and item caches and publishes an event even for a deletion-only sync,
// and the deleted ghazal itself is never in the changed map, so an
// event consumer cannot resurrect it. Verses is a slice, so Go's `!=`
// can't compare two Fortune values directly — ContentHash is the
// canonical stand-in, compared against the pre-sync snapshot together
// with order and provenance.
func (s *Store) UpsertAll(ctx context.Context, items map[string]Fortune) (map[string]Fortune, []string, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	if err := diskcap.CheckMongoCached(ctx, s.coll.Database(), diskcap.EstimateMapBytes(items)); err != nil {
		return nil, nil, err
	}
	// Duplicate final orders can never satisfy the unique index; reject
	// before any write so a malformed corpus leaves the stored one intact.
	seenOrders := make(map[int]string, len(items))
	for id, f := range items {
		if prev, dup := seenOrders[f.Order]; dup {
			return nil, nil, fmt.Errorf("fortune store: duplicate order %d for %q and %q", f.Order, prev, id)
		}
		seenOrders[f.Order] = id
	}
	// Pre-sync snapshot of every stored record, including ones this sync
	// deletes: change detection and the temporary-order phase both need
	// the deleted records too.
	existing := map[string]Fortune{}
	cur, err := s.coll.Find(ctx, bson.M{})
	if err != nil {
		return nil, nil, fmt.Errorf("fortune store: read existing: %w", err)
	}
	for cur.Next(ctx) {
		var doc Fortune
		if err := cur.Decode(&doc); err != nil {
			cur.Close(ctx)
			return nil, nil, fmt.Errorf("fortune store: decode existing: %w", err)
		}
		existing[doc.ID] = doc
	}
	if err := cur.Err(); err != nil {
		cur.Close(ctx)
		return nil, nil, fmt.Errorf("fortune store: read existing: %w", err)
	}
	cur.Close(ctx)

	var deleted []string
	for id := range existing {
		if _, ok := items[id]; !ok {
			deleted = append(deleted, id)
		}
	}
	sort.Strings(deleted)

	// Two-phase order (E2-P1-04): move EVERY existing record — including
	// ghazals this sync deletes — to a unique temporary negative order
	// first, so a deletion plus the shift of every later ghazal (the
	// normal Ganjoor removal) cannot hit the unique order index
	// mid-sync and freeze the corpus. Temporary magnitudes exceed every
	// stored order, so they collide with neither stored orders (even
	// negatives left by an interrupted sync) nor final positive orders.
	if len(existing) > 0 {
		maxAbs := 0
		for _, doc := range existing {
			if doc.Order > maxAbs {
				maxAbs = doc.Order
			}
			if -doc.Order > maxAbs {
				maxAbs = -doc.Order
			}
		}
		ids := make([]string, 0, len(existing))
		for id := range existing {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for i, id := range ids {
			temp := -(maxAbs + 1 + i)
			if _, err := s.coll.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"order": temp}}); err != nil {
				return nil, nil, fmt.Errorf("fortune store: temp order %q: %w", id, err)
			}
		}
	}
	changed := make(map[string]Fortune, len(items))
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, f := range items {
		var before Fortune
		err := s.coll.FindOneAndReplace(ctx, bson.M{"_id": id}, f, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = f
		case err != nil:
			return changed, nil, fmt.Errorf("fortune store: upsert %q: %w", id, err)
		default:
			prev, ok := existing[id]
			if !ok || prev.ContentHash != f.ContentHash || prev.Order != f.Order ||
				prev.SourceURL != f.SourceURL || prev.License != f.License || prev.Source != f.Source {
				changed[id] = f
			}
		}
	}
	// Complete-corpus reconciliation, after the final orders are in:
	// ghazals removed upstream do not stay in the catalog forever.
	if len(deleted) > 0 {
		if _, err := s.coll.DeleteMany(ctx, bson.M{"_id": bson.M{"$in": deleted}}); err != nil {
			return changed, nil, fmt.Errorf("fortune store: delete stale: %w", err)
		}
	}
	return changed, deleted, nil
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
