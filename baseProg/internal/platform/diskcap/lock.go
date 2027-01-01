package diskcap

// Atomic store lock for count-then-insert cap checks (round 3,
// checkpoint 106): a per-owner record cap and the disk estimate
// check are only correct under concurrency when counting,
// estimating and inserting happen as one critical section in the
// same store that holds the records. MongoLock is that section:
// one lock document per key, claimed by insert (unique _id) or by
// conditional takeover of an expired lease, renewed by heartbeat
// while held, and released only by its token owner. A crashed
// holder's lease expires and the next waiter takes over, so the
// lock never wedges and no reservation counter can drift from
// the real records: counts are always read from the records
// themselves inside the section, so deletes, terminal states and
// TTL expiry free space exactly as the cap semantics say.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// ErrLockUnavailable is returned when the lock cannot be claimed
// in time or the store is unreachable; callers fail closed.
var ErrLockUnavailable = errors.New("diskcap: cap lock unavailable")

const (
	defaultLockLease = 30 * time.Second
	defaultLockWait  = 30 * time.Second
	lockPollInterval = 10 * time.Millisecond
)

// MongoLock is one held cap lock. Release must be called exactly
// once; Lost reports whether the lease was taken over (heartbeat
// renewal failed), in which case the holder must not write.
type MongoLock struct {
	coll  *mongo.Collection
	key   string
	token string
	lease time.Duration

	lost     atomic.Bool
	stop     chan struct{}
	done     chan struct{}
	released sync.Once
}

// AcquireMongoLock claims the lock document key in coll, waiting
// up to wait (default 30s) for a live holder and taking over an
// expired lease atomically. The lease (default 30s) is renewed by
// heartbeat while held. Context cancellation aborts the wait.
func AcquireMongoLock(ctx context.Context, coll *mongo.Collection, key string, lease, wait time.Duration) (*MongoLock, error) {
	if coll == nil || key == "" {
		return nil, fmt.Errorf("%w: no lock store", ErrLockUnavailable)
	}
	if lease <= 0 {
		lease = defaultLockLease
	}
	if wait <= 0 {
		wait = defaultLockWait
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrLockUnavailable, err)
	}
	token := hex.EncodeToString(raw)
	deadline := time.Now().Add(wait)
	for {
		now := time.Now().UTC()
		_, err := coll.InsertOne(ctx, bson.M{
			"_id": key, "token": token, "expires_at": now.Add(lease),
		})
		if err == nil {
			return startLock(coll, key, token, lease), nil
		}
		if !mongo.IsDuplicateKeyError(err) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %v", ErrLockUnavailable, err)
		}
		// Someone holds it: take over only an expired lease,
		// conditionally, so two waiters cannot both win.
		res, err := coll.UpdateOne(ctx,
			bson.M{"_id": key, "expires_at": bson.M{"$lte": now}},
			bson.M{"$set": bson.M{"token": token, "expires_at": now.Add(lease)}})
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("%w: %v", ErrLockUnavailable, err)
		}
		if res.MatchedCount == 1 {
			return startLock(coll, key, token, lease), nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("%w: key %s held", ErrLockUnavailable, key)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lockPollInterval):
		}
	}
}

func startLock(coll *mongo.Collection, key, token string, lease time.Duration) *MongoLock {
	l := &MongoLock{
		coll: coll, key: key, token: token, lease: lease,
		stop: make(chan struct{}), done: make(chan struct{}),
	}
	go l.heartbeat()
	return l
}

// heartbeat renews the lease at lease/3 intervals. A renewal
// that matches nothing means the lease expired and was taken
// over; the lock is marked lost so the holder aborts its write.
func (l *MongoLock) heartbeat() {
	defer close(l.done)
	interval := l.lease / 3
	if interval <= 0 {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			ctx, cancel := context.WithTimeout(context.Background(), interval)
			res, err := l.coll.UpdateOne(ctx,
				bson.M{"_id": l.key, "token": l.token},
				bson.M{"$set": bson.M{"expires_at": time.Now().UTC().Add(l.lease)}})
			cancel()
			if err == nil && res.MatchedCount == 0 {
				l.lost.Store(true)
				return
			}
		}
	}
}

// Lost reports whether this lock's lease was taken over. Callers
// check it immediately before the guarded insert.
func (l *MongoLock) Lost() bool { return l.lost.Load() }

// Release deletes the lock document only if this holder still
// owns it, and stops the heartbeat. It uses a fresh bounded
// context so a cancelled request context cannot leak the lock
// until lease expiry.
func (l *MongoLock) Release() {
	l.released.Do(func() {
		close(l.stop)
		<-l.done
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = l.coll.DeleteOne(ctx, bson.M{"_id": l.key, "token": l.token})
	})
}
