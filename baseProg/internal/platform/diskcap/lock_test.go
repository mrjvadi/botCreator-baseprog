package diskcap

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Round 3 (checkpoint 106): the cap lock serializes concurrent
// holders in the same store, releases for the next waiter,
// takes over an expired lease and fails closed on a live one.
func TestRound3MongoLockSerializesAndReleases(t *testing.T) {
	db := testDB(t)
	coll := db.Collection("cap_locks")
	ctx := context.Background()

	const n = 10
	var inside, maxInside atomic.Int64
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			lock, err := AcquireMongoLock(ctx, coll, "k", 0, 0)
			if err != nil {
				errs[i] = err
				return
			}
			cur := inside.Add(1)
			for {
				old := maxInside.Load()
				if cur <= old || maxInside.CompareAndSwap(old, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			inside.Add(-1)
			lock.Release()
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("holder %d err = %v", i, err)
		}
	}
	if maxInside.Load() != 1 {
		t.Fatalf("max concurrent holders = %d, want exactly 1", maxInside.Load())
	}
	if count, _ := coll.CountDocuments(ctx, bson.M{}); count != 0 {
		t.Fatalf("lock documents after release = %d, want 0 (no leak)", count)
	}

	// Expired lease from a crashed holder is taken over.
	if _, err := coll.InsertOne(ctx, bson.M{
		"_id": "stale", "token": "dead",
		"expires_at": time.Now().UTC().Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	lock, err := AcquireMongoLock(ctx, coll, "stale", 0, time.Second)
	if err != nil {
		t.Fatalf("expired lease takeover err = %v", err)
	}
	lock.Release()

	// A live lease is never stolen; the waiter fails closed.
	if _, err := coll.InsertOne(ctx, bson.M{
		"_id": "live", "token": "alive",
		"expires_at": time.Now().UTC().Add(time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := AcquireMongoLock(ctx, coll, "live", 0, 200*time.Millisecond); !errors.Is(err, ErrLockUnavailable) {
		t.Fatalf("live lease err = %v, want ErrLockUnavailable", err)
	}
	var doc struct {
		Token string `bson:"token"`
	}
	if err := coll.FindOne(ctx, bson.M{"_id": "live"}).Decode(&doc); err != nil || doc.Token != "alive" {
		t.Fatalf("live lease doc = %+v %v, want untouched", doc, err)
	}
}
