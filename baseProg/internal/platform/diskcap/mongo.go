package diskcap

import (
	"context"
	"fmt"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Real Mongo disk footprint (LAW-BASEPROG-DISK-01, round 2): the
// service-owned disk of the mongo service is its whole data volume,
// not dbStats.totalSize alone. Measured on the owner server
// 2027-01-01: totalSize 1587007488 but the volume 1948205628; the
// difference is the WiredTiger journal (314572800), diagnostic.data
// (43138075, capped at 50 MB by compose) and a few MB of other files
// and free space inside WiredTiger files. The guard therefore
// measures totalSize plus the explicit overhead below, which lands
// slightly above the real volume (conservative, never under).
const (
	// MongoJournalBytes is the WiredTiger journal allocation.
	MongoJournalBytes int64 = 314_572_800
	// MongoDiagnosticBytes is the diagnostic.data cap set in
	// compose (diagnosticDataCollectionDirectorySizeMB=50).
	MongoDiagnosticBytes int64 = 50 << 20
	// MongoMarginBytes covers mongod.lock, _mdb_catalog, other
	// small files and free space inside the volume that totalSize
	// does not report.
	MongoMarginBytes int64 = 16 << 20
	// MongoOverheadBytes is everything in the volume that
	// dbStats.totalSize does not count.
	MongoOverheadBytes = MongoJournalBytes + MongoDiagnosticBytes + MongoMarginBytes
)

// mongoStats is the dbStats subset the guard measures.
type mongoStats struct {
	TotalSize int64 `bson:"totalSize"`
}

// Guard is the Mongo disk-cap guard state. totalSize only moves at
// a WiredTiger checkpoint (about once a minute), so a fresh insert
// is invisible to dbStats for a while; the guard therefore also
// counts every byte it has admitted since the measurement last
// grew, so back-to-back writes cannot jointly cross the cap while
// dbStats still shows the old number. Admitted bytes are retired
// only as totalSize actually grows past them.
type Guard struct {
	capBytes   int64
	overhead   int64
	cacheTTL   time.Duration
	mu         sync.Mutex
	measured   int64 // last totalSize + overhead
	admissions []admission
	measureAt  time.Time
	measureEr  error
}

// NewGuard builds a guard with an explicit cap and overhead (tests
// use a small cap against a temporary Mongo).
func NewGuard(capBytes, overhead int64) *Guard {
	return &Guard{capBytes: capBytes, overhead: overhead, cacheTTL: time.Minute}
}

// admission is one admitted write not yet visible in totalSize.
type admission struct {
	at    time.Time
	bytes int64
}

// admissionWindow bounds how long an admitted write is counted on
// top of the measurement: two WiredTiger checkpoint cycles (60
// seconds each). After that the bytes are either inside totalSize
// or reused free space, so counting them longer would false-reject
// steady-state writes that reuse freed pages.
const admissionWindow = 2 * time.Minute

var defaultGuard = NewGuard(CapBytes, MongoOverheadBytes)

// admittedLocked sums admissions inside the window, pruning older
// ones. Caller holds g.mu.
func (g *Guard) admittedLocked(now time.Time) int64 {
	var total int64
	kept := g.admissions[:0]
	for _, a := range g.admissions {
		if now.Sub(a.at) <= admissionWindow {
			kept = append(kept, a)
			total += a.bytes
		}
	}
	g.admissions = kept
	return total
}

// measureLocked refreshes the measurement when forced or stale.
// Caller holds g.mu.
func (g *Guard) measureLocked(ctx context.Context, db *mongo.Database, force bool) error {
	if !force && !g.measureAt.IsZero() && time.Since(g.measureAt) <= g.cacheTTL {
		return g.measureEr
	}
	var stats mongoStats
	err := db.RunCommand(ctx, bson.D{{Key: "dbStats", Value: 1}}).Decode(&stats)
	g.measureAt = time.Now()
	if err != nil {
		g.measureEr = err
		return err
	}
	g.measureEr = nil
	g.measured = stats.TotalSize + g.overhead
	return nil
}

// UsedBytes measures the real service disk: dbStats.totalSize plus
// journal, diagnostic and margin overhead, plus bytes admitted
// since the measurement last grew (checkpoint lag).
func (g *Guard) UsedBytes(ctx context.Context, db *mongo.Database) (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.measureLocked(ctx, db, true); err != nil {
		return 0, err
	}
	return g.measured + g.admittedLocked(time.Now()), nil
}

// Check rejects a Mongo write that would cross the cap, before the
// write. A measurement error is fail-closed. At or above 80 percent
// of the cap it logs the diskcap WARNING with the real number.
func (g *Guard) Check(ctx context.Context, db *mongo.Database, incoming int64, cached bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.measureLocked(ctx, db, !cached); err != nil {
		return fmt.Errorf("%w: measure mongo: %v", ErrCapExceeded, err)
	}
	used := g.measured + g.admittedLocked(time.Now())
	WarnIfNeeded("mongo", used)
	if err := CheckCap(g.capBytes, used, incoming); err != nil {
		return err
	}
	if incoming > 0 {
		g.admissions = append(g.admissions, admission{at: time.Now(), bytes: incoming})
	}
	return nil
}

// MongoUsedBytes measures the real Mongo service disk footprint
// (totalSize + journal + diagnostic + margin + admitted bytes not
// yet checkpointed), not totalSize alone.
func MongoUsedBytes(ctx context.Context, db *mongo.Database) (int64, error) {
	return defaultGuard.UsedBytes(ctx, db)
}

// MongoReport is the mongo usage report from the same measurement
// the guard enforces; the periodic reporter logs it.
func MongoReport(ctx context.Context, db *mongo.Database) (Report, error) {
	used, err := MongoUsedBytes(ctx, db)
	if err != nil {
		return Report{}, err
	}
	return ReportFor("mongo", used), nil
}

// CheckMongo rejects a Mongo write that would cross the cap. A
// measurement error is fail-closed: the write does not happen.
func CheckMongo(ctx context.Context, db *mongo.Database, incoming int64) error {
	return defaultGuard.Check(ctx, db, incoming, false)
}

// CheckMongoCached is CheckMongo with a 60 second measurement cache
// for hot write paths; admitted bytes still accumulate against the
// cap between measurements, so the cache cannot over-admit.
func CheckMongoCached(ctx context.Context, db *mongo.Database, incoming int64) error {
	return defaultGuard.Check(ctx, db, incoming, true)
}

// EstimateBytes estimates the on-disk size of one document for the
// guard's incoming-bytes check: its BSON length, or a conservative
// 512 bytes when it cannot be marshaled.
func EstimateBytes(v any) int64 {
	b, err := bson.Marshal(v)
	if err != nil || len(b) == 0 {
		return 512
	}
	return int64(len(b))
}

// EstimateMapBytes sums EstimateBytes over a batch of documents.
func EstimateMapBytes[V any](items map[string]V) int64 {
	var total int64
	for _, v := range items {
		total += EstimateBytes(v)
	}
	return total
}
