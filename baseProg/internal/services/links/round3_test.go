package links

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"baseprog/internal/core"
)

// Round 3 (checkpoint 106): the per-owner link cap and the disk
// estimate check are atomic under concurrency. Cap 2 with 10
// concurrent creates gives exactly 2 successes, 8 explicit cap
// errors, exactly 2 records, and the losers' unit charge is
// refunded.

func concurrentCreates(svc *Service, ctx context.Context, n int) ([][]byte, []error) {
	outs := make([][]byte, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outs[i], errs[i] = svc.create(ctx, []byte(fmt.Sprintf(
				`{"target":"https://example.com/page%d"}`, i)))
		}(i)
	}
	wg.Wait()
	return outs, errs
}

func countCreateOutcome(t *testing.T, errs []error, wantErr string) (ok, rejected int) {
	t.Helper()
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case strings.Contains(err.Error(), wantErr):
			rejected++
		default:
			t.Fatalf("create %d err = %v, want nil or %s", i, err, wantErr)
		}
	}
	return ok, rejected
}

func linksUsed(t *testing.T, svc *Service) int64 {
	t.Helper()
	used, err := svc.quota.Used(context.Background(), "links",
		core.Caller{Owner: "linkowner", KeyID: "key1"})
	if err != nil {
		t.Fatal(err)
	}
	return used
}

func TestRound3ConcurrentLinkCap(t *testing.T) {
	svc := testService(t)
	if svc.coll == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	svc.cfg.MaxLinksPerOwner = 2
	owner := ctxFor("linkowner", "key1")
	outs, errs := concurrentCreates(svc, owner, 10)
	if ok, rejected := countCreateOutcome(t, errs, "link_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("link cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	if n, _ := svc.coll.CountDocuments(context.Background(), bson.M{}); n != 2 {
		t.Fatalf("links = %d, want exactly 2", n)
	}
	if used := linksUsed(t, svc); used != 2 {
		t.Fatalf("daily units = %d, want 2 (losers refunded)", used)
	}
	// Disabling keeps the record and frees no slot.
	var code string
	for _, o := range outs {
		var view map[string]any
		if json.Unmarshal(o, &view) == nil && view["code"] != nil {
			code = view["code"].(string)
			break
		}
	}
	if _, err := svc.disable(owner, []byte(`{"code":"`+code+`"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.create(owner, []byte(`{"target":"https://example.com/more"}`)); err == nil ||
		!strings.Contains(err.Error(), "link_cap_exceeded") {
		t.Fatalf("create after disable err = %v, want link_cap_exceeded", err)
	}
	// Record removal (TTL expiry) frees the slot.
	if _, err := svc.coll.DeleteOne(context.Background(), bson.M{"code": code}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.create(owner, []byte(`{"target":"https://example.com/more"}`)); err != nil {
		t.Fatalf("create after expiry err = %v", err)
	}
}

func TestRound3DiskCapLinksConcurrentAndRefund(t *testing.T) {
	svc := testService(t)
	if svc.coll == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	svc.cfg.MaxLinksPerOwner = 100
	svc.diskCapBytes = 2 * linkRecordBytes
	owner := ctxFor("linkowner", "key1")
	_, errs := concurrentCreates(svc, owner, 10)
	if ok, rejected := countCreateOutcome(t, errs, "disk_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("disk cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	used, err := svc.diskEstimate(context.Background())
	if err != nil || used != 2*linkRecordBytes {
		t.Fatalf("disk estimate = %d %v, want exactly %d, never over cap", used, err, 2*linkRecordBytes)
	}
	if units := linksUsed(t, svc); units != 2 {
		t.Fatalf("daily units = %d, want 2 (losers refunded)", units)
	}
	// Insert failure refunds too: a taken code and an invalid
	// code charge nothing.
	svc.diskCapBytes = 0
	out, err := svc.create(owner, []byte(`{"target":"https://example.com/a","code":"taken1"}`))
	if err != nil {
		t.Fatalf("create taken1 = %s %v", out, err)
	}
	if _, err := svc.create(owner, []byte(`{"target":"https://example.com/b","code":"taken1"}`)); err == nil ||
		!strings.Contains(err.Error(), "code_taken") {
		t.Fatalf("duplicate code err = %v, want code_taken", err)
	}
	if _, err := svc.create(owner, []byte(`{"target":"https://example.com/c","code":"x"}`)); err == nil ||
		!strings.Contains(err.Error(), "invalid_code") {
		t.Fatalf("invalid code err = %v, want invalid_code", err)
	}
	if units := linksUsed(t, svc); units != 3 {
		t.Fatalf("daily units = %d, want 3 (failed inserts refunded)", units)
	}
}

func TestRound3StatsBucketDiskCapConcurrent(t *testing.T) {
	svc := testService(t)
	if svc.coll == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("linkowner", "key1")
	for i := 0; i < 2; i++ {
		if _, err := svc.create(owner, []byte(fmt.Sprintf(
			`{"target":"https://example.com/s%d"}`, i))); err != nil {
			t.Fatal(err)
		}
	}
	svc.diskCapBytes = 2*linkRecordBytes + statsRecordBytes
	now := time.Now().UTC()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			svc.writeStatsBucket(context.Background(), fmt.Sprintf("code%d", i), now)
		}(i)
	}
	wg.Wait()
	if n, _ := svc.stats.CountDocuments(context.Background(), bson.M{}); n != 1 {
		t.Fatalf("stats buckets = %d, want exactly 1 under the disk cap", n)
	}
	used, err := svc.diskEstimate(context.Background())
	if err != nil || used != svc.diskCapBytes {
		t.Fatalf("disk estimate = %d %v, want exactly cap %d", used, err, svc.diskCapBytes)
	}
	// The existing bucket still counts clicks with no new space.
	var row struct {
		Code   string `bson:"code"`
		Clicks int64  `bson:"clicks"`
	}
	if err := svc.stats.FindOne(context.Background(), bson.M{}).Decode(&row); err != nil {
		t.Fatal(err)
	}
	svc.writeStatsBucket(context.Background(), row.Code, now)
	var after struct {
		Clicks int64 `bson:"clicks"`
	}
	if err := svc.stats.FindOne(context.Background(), bson.M{"code": row.Code}).Decode(&after); err != nil {
		t.Fatal(err)
	}
	if after.Clicks != row.Clicks+1 {
		t.Fatalf("clicks = %d, want %d", after.Clicks, row.Clicks+1)
	}
}
