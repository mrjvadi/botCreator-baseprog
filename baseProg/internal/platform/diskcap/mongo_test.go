package diskcap

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"log"
	"os"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// testDB connects to the temporary Mongo (MONGO_TEST_URL, default
// 127.0.0.1:27018 like the news tests) or skips: skip is not green.
func testDB(t *testing.T) *mongo.Database {
	t.Helper()
	url := os.Getenv("MONGO_TEST_URL")
	if url == "" {
		url = "mongodb://127.0.0.1:27018"
	}
	client, err := mongo.Connect(options.Client().ApplyURI(url))
	if err != nil {
		t.Skipf("mongo not reachable: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo not reachable (set MONGO_TEST_URL): %v", err)
	}
	db := client.Database("bp_diskcap_test")
	t.Cleanup(func() { db.Drop(context.Background()) })
	return db
}

func rawTotalSize(t *testing.T, db *mongo.Database) int64 {
	t.Helper()
	var stats struct {
		TotalSize int64 `bson:"totalSize"`
	}
	if err := db.RunCommand(context.Background(), bson.D{{Key: "dbStats", Value: 1}}).Decode(&stats); err != nil {
		t.Fatal(err)
	}
	return stats.TotalSize
}

// Round 2 defect 2: the guard measures the real service disk
// (totalSize + journal + diagnostic + margin), not totalSize alone,
// and admitted writes count against the cap immediately, fresh and
// cached, even while totalSize has not checkpointed the insert.
func TestMongoGuardRealMeasurementAndAdmission(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	// One incompressible document so storage really grows.
	blob := make([]byte, 12<<20)
	if _, err := rand.Read(blob); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Collection("probe").InsertOne(ctx, bson.M{"blob": blob}); err != nil {
		t.Fatal(err)
	}
	guard := NewGuard(CapBytes, MongoOverheadBytes)
	used, err := guard.UsedBytes(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	total := rawTotalSize(t, db)
	if used < total+MongoJournalBytes+MongoDiagnosticBytes {
		t.Fatalf("used=%d must include journal+diagnostic over totalSize=%d", used, total)
	}
	if used-total != MongoOverheadBytes {
		t.Fatalf("used-totalSize=%d, want explicit overhead %d", used-total, MongoOverheadBytes)
	}

	// A guard whose cap leaves exactly 10 MiB of headroom.
	tight := NewGuard(used+(10<<20), MongoOverheadBytes)
	if err := tight.Check(ctx, db, 11<<20, false); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("crossing write (fresh) not rejected: %v", err)
	}
	if err := tight.Check(ctx, db, 8<<20, false); err != nil {
		t.Fatalf("fitting write (fresh) rejected: %v", err)
	}
	// The admitted 8 MiB counts at once: a second 8 MiB crosses,
	// cached and fresh alike, although dbStats totalSize has not
	// necessarily checkpointed anything yet.
	if err := tight.Check(ctx, db, 8<<20, true); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("second write (cached) not rejected: %v", err)
	}
	if err := tight.Check(ctx, db, 8<<20, false); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("second write (fresh) not rejected: %v", err)
	}
	if err := tight.Check(ctx, db, 2<<20, true); err != nil {
		t.Fatalf("write exactly to the cap rejected: %v", err)
	}
}

// Round 2 defect 3: at 80 percent and above the system itself
// warns, with the real byte number (mongo at 97.4 percent of the
// cap on the owner server).
func TestWarnIfNeededLogsWarning(t *testing.T) {
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)

	if lvl := WarnIfNeeded("mongo", 1_948_125_436); lvl != LevelWarn {
		t.Fatalf("level=%v, want warn", lvl)
	}
	out := buf.String()
	for _, want := range []string{"WARNING", "service=mongo", "used=1948125436", "level=warn"} {
		if !strings.Contains(out, want) {
			t.Fatalf("warning log %q missing %q", out, want)
		}
	}
	buf.Reset()
	if lvl := WarnIfNeeded("cdn", 78_226_023); lvl != LevelOK {
		t.Fatalf("level=%v, want ok", lvl)
	}
	if buf.Len() != 0 {
		t.Fatalf("no warning expected under 80 percent, got %q", buf.String())
	}
	rep := ReportFor("mongo", 1_948_125_436)
	if rep.Level != LevelWarn || rep.Percent() < 97.4 || rep.Percent() > 97.5 {
		t.Fatalf("report=%+v percent=%.2f", rep, rep.Percent())
	}
}
