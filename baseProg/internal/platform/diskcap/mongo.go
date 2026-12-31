package diskcap

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// MongoUsedBytes measures the database disk footprint (storage plus
// indexes) reported by dbStats.
func MongoUsedBytes(ctx context.Context, db *mongo.Database) (int64, error) {
	var stats struct {
		TotalSize int64 `bson:"totalSize"`
	}
	if err := db.RunCommand(ctx, bson.D{{Key: "dbStats", Value: 1}}).Decode(&stats); err != nil {
		return 0, err
	}
	return stats.TotalSize, nil
}

// CheckMongo rejects a Mongo write that would cross the cap. A
// measurement error is fail-closed: the write does not happen.
func CheckMongo(ctx context.Context, db *mongo.Database, incoming int64) error {
	used, err := MongoUsedBytes(ctx, db)
	if err != nil {
		return fmt.Errorf("%w: measure mongo: %v", ErrCapExceeded, err)
	}
	return Check(used, incoming)
}

// Cached measurement for hot write paths: dbStats at most once a
// minute; a failed measurement stays fail-closed until it succeeds.
var mongoCache struct {
	sync.Mutex
	used int64
	err  error
	at   time.Time
}

// CheckMongoCached is CheckMongo with a 60 second measurement cache.
func CheckMongoCached(ctx context.Context, db *mongo.Database, incoming int64) error {
	mongoCache.Lock()
	if time.Since(mongoCache.at) > time.Minute {
		mongoCache.used, mongoCache.err = MongoUsedBytes(ctx, db)
		mongoCache.at = time.Now()
	}
	used, err := mongoCache.used, mongoCache.err
	mongoCache.Unlock()
	if err != nil {
		return fmt.Errorf("%w: measure mongo: %v", ErrCapExceeded, err)
	}
	return Check(used, incoming)
}
