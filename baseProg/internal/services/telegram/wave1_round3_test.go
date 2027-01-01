package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Round 3 (checkpoint 106): count caps and the disk estimate
// check are atomic under concurrency. Cap 2 with 10 concurrent
// requests gives exactly 2 successes, 8 explicit cap errors,
// exactly 2 records, and no charge for the losers.

func concurrentCalls(n int, fn func(i int) ([]byte, error)) ([][]byte, []error) {
	outs := make([][]byte, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outs[i], errs[i] = fn(i)
		}(i)
	}
	wg.Wait()
	return outs, errs
}

func countOutcome(t *testing.T, errs []error, wantErr string) (ok, rejected int) {
	t.Helper()
	for i, err := range errs {
		switch {
		case err == nil:
			ok++
		case strings.Contains(err.Error(), wantErr):
			rejected++
		default:
			t.Fatalf("call %d err = %v, want nil or %s", i, err, wantErr)
		}
	}
	return ok, rejected
}

func TestWave1Round3ConcurrentBotCap(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	q.cfg.MaxBotsPerOwner = 2
	owner := ctxFor("proj", "key1")
	outs, errs := concurrentCalls(10, func(i int) ([]byte, error) {
		return q.botRegister(owner, []byte(`{"bot_token":"`+testToken+`"}`))
	})
	if ok, rejected := countOutcome(t, errs, "bot_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("bot cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	if n, _ := q.bots.CountDocuments(context.Background(), bson.M{}); n != 2 {
		t.Fatalf("bots = %d, want exactly 2", n)
	}
	out, err := q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"daily_units_used":2`) {
		t.Fatalf("usage = %s %v, want daily_units_used 2 (losers uncharged)", out, err)
	}
	// Deleting a bot frees its slot.
	var botID string
	for _, o := range outs {
		var resp map[string]any
		if json.Unmarshal(o, &resp) == nil && resp["bot_id"] != nil {
			botID = resp["bot_id"].(string)
			break
		}
	}
	if _, err := q.botDelete(owner, []byte(`{"bot_id":"`+botID+`"}`)); err != nil {
		t.Fatal(err)
	}
	registerBot(t, q, owner)
	if n, _ := q.bots.CountDocuments(context.Background(), bson.M{}); n != 2 {
		t.Fatalf("bots after delete+register = %d, want 2", n)
	}
}

func TestWave1Round3ConcurrentQueueCap(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	q.cfg.MaxQueuePerOwner = 2
	send := func(key string) ([]byte, error) {
		return q.send(owner, []byte(`{"bot_id":"`+botID+`","chat_id":"111","text":"hi","idempotency_key":"`+key+`"}`))
	}
	_, errs := concurrentCalls(10, func(i int) ([]byte, error) {
		return send(fmt.Sprintf("k%d", i))
	})
	if ok, rejected := countOutcome(t, errs, "queue_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("queue cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	if n, _ := q.jobs.CountDocuments(context.Background(), bson.M{}); n != 2 {
		t.Fatalf("jobs = %d, want exactly 2", n)
	}
	out, err := q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"daily_units_used":3`) {
		t.Fatalf("usage = %s %v, want daily_units_used 3 (1 register + 2 sends)", out, err)
	}
	// Replay of an existing key under a full queue is a replay,
	// never a cap error and never a second charge.
	var winner jobDoc
	if err := q.jobs.FindOne(context.Background(), bson.M{"status": "queued"}).Decode(&winner); err != nil {
		t.Fatal(err)
	}
	replay, err := send(winner.IdempotencyKey)
	if err != nil || !strings.Contains(string(replay), `"replay":true`) {
		t.Fatalf("replay under full queue = %s %v", replay, err)
	}
	// Cancelling frees a slot.
	if _, err := q.cancel(owner, []byte(`{"job_id":"`+winner.JobID+`"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := send("after-cancel"); err != nil {
		t.Fatalf("send after cancel err = %v", err)
	}
	// A terminal job frees its slot too.
	if _, err := q.jobs.UpdateOne(context.Background(),
		bson.M{"status": "queued"},
		bson.M{"$set": bson.M{"status": "sent"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := send("after-terminal"); err != nil {
		t.Fatalf("send after terminal err = %v", err)
	}
}

func TestWave1Round3DiskCapBotsConcurrent(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	q.cfg.MaxBotsPerOwner = 100
	q.diskCapBytes = 2 * botRecordBytes
	owner := ctxFor("proj", "key1")
	_, errs := concurrentCalls(10, func(i int) ([]byte, error) {
		return q.botRegister(owner, []byte(`{"bot_token":"`+testToken+`"}`))
	})
	if ok, rejected := countOutcome(t, errs, "disk_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("disk cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	used, err := q.diskEstimate(context.Background())
	if err != nil || used != 2*botRecordBytes {
		t.Fatalf("disk estimate = %d %v, want exactly %d, never over cap", used, err, 2*botRecordBytes)
	}
	out, err := q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"daily_units_used":2`) {
		t.Fatalf("usage = %s %v, want daily_units_used 2 (losers uncharged)", out, err)
	}
}

func TestWave1Round3DiskCapQueueConcurrent(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	q.cfg.MaxQueuePerOwner = 100
	q.diskCapBytes = botRecordBytes + 2*jobRecordBytes
	_, errs := concurrentCalls(10, func(i int) ([]byte, error) {
		return q.send(owner, []byte(fmt.Sprintf(
			`{"bot_id":"%s","chat_id":"111","text":"hi","priority":"broadcast","paid_broadcast":true,"idempotency_key":"d%d"}`,
			botID, i)))
	})
	if ok, rejected := countOutcome(t, errs, "disk_cap_exceeded"); ok != 2 || rejected != 8 {
		t.Fatalf("disk cap ok=%d rejected=%d, want exactly 2 and 8", ok, rejected)
	}
	if n, _ := q.jobs.CountDocuments(context.Background(), bson.M{}); n != 2 {
		t.Fatalf("jobs = %d, want exactly 2", n)
	}
	used, err := q.diskEstimate(context.Background())
	if err != nil || used != q.diskCapBytes {
		t.Fatalf("disk estimate = %d %v, want exactly cap %d", used, err, q.diskCapBytes)
	}
	out, err := q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"daily_units_used":3`) {
		t.Fatalf("usage = %s %v, want daily_units_used 3 (losers uncharged)", out, err)
	}
	if got := q.starsUsed(context.Background(), "proj/key1"); got != 200 {
		t.Fatalf("stars = %d milli, want exactly 200 (2 winners, losers uncharged)", got)
	}
}

func TestWave1Round3BlockedRecordDiskCapConcurrent(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	q.diskCapBytes = blockedRecordBytes
	now := time.Now().UTC()
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			q.writeBlockedRecord(context.Background(), "bot", fmt.Sprintf("chat%d", i), now)
		}(i)
	}
	wg.Wait()
	if n, _ := q.blocked.CountDocuments(context.Background(), bson.M{}); n != 1 {
		t.Fatalf("blocked records = %d, want exactly 1 under the disk cap", n)
	}
	used, err := q.diskEstimate(context.Background())
	if err != nil || used != blockedRecordBytes {
		t.Fatalf("disk estimate = %d %v, want exactly %d", used, err, blockedRecordBytes)
	}
}
