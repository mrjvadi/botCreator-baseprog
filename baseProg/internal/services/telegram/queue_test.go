package telegram

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/telegramapi"
)

func testQueue(t *testing.T, fake *FakeSender) *queue {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	key := make([]byte, 32)
	for i := range key {
		key[i] = byte(i + 1)
	}
	t.Setenv("TG_QUEUE_TEST_KEY", hex.EncodeToString(key))
	cfg := platformconfig.TelegramConfig{
		QueueEnabled: true, SenderMode: "fake", SealingKeyEnv: "TG_QUEUE_TEST_KEY",
		DailyUnitCap: 1000, DailyStarCapMilli: 250, MaxQueuePerOwner: 100,
		JobRetentionDays: 7, APIBaseURL: "https://api.telegram.org",
	}
	var db *mongo.Database
	if url := os.Getenv("MONGO_TEST_URL"); url != "" {
		client, err := mongo.Connect(options.Client().ApplyURI(url))
		if err == nil {
			db = client.Database("telegram_queue_test")
			t.Cleanup(func() { _ = db.Drop(context.Background()) })
		}
	}
	return newQueue(Config{
		TelegramConfig: cfg,
		Redis:          redis.NewClient(&redis.Options{Addr: mr.Addr()}),
		Mongo:          db, Sender: fake,
	})
}

func ctxFor(owner, key string) context.Context {
	return core.WithCaller(context.Background(), core.Caller{Owner: owner, KeyID: key})
}

const testToken = "123456789:AAEabcdefghijklmnopqrstuvwxyz0123456789"

func registerBot(t *testing.T, q *queue, ctx context.Context) string {
	t.Helper()
	out, err := q.botRegister(ctx, []byte(`{"bot_token":"`+testToken+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), testToken) {
		t.Fatal("bot token leaked in register response")
	}
	var resp map[string]any
	if json.Unmarshal(out, &resp) != nil || resp["bot_id"] == "" {
		t.Fatalf("register = %s", out)
	}
	return resp["bot_id"].(string)
}

func TestQueuePriorityIdempotencyAndDelivery(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	// Broadcast queued first, transactional second: worker must
	// deliver transactional first.
	for _, job := range []string{
		`{"bot_id":"` + botID + `","chat_id":"111","text":"promo","priority":"broadcast","idempotency_key":"k1"}`,
		`{"bot_id":"` + botID + `","chat_id":"222","text":"otp code","priority":"transactional","idempotency_key":"k2"}`,
	} {
		if _, err := q.send(owner, []byte(job)); err != nil {
			t.Fatal(err)
		}
	}
	// Replay of k1 returns the same job and does not requeue.
	out, err := q.send(owner, []byte(`{"bot_id":"`+botID+`","chat_id":"111","text":"promo","priority":"broadcast","idempotency_key":"k1"}`))
	if err != nil || !strings.Contains(string(out), `"replay":true`) {
		t.Fatalf("replay = %s %v", out, err)
	}
	// Another owner cannot send with this bot.
	other := ctxFor("other", "key2")
	if _, err := q.send(other, []byte(`{"bot_id":"`+botID+`","chat_id":"333","text":"x","idempotency_key":"k3"}`)); err == nil {
		t.Fatal("cross-owner bot send accepted")
	}
	for i := 0; i < 2; i++ {
		worked, err := q.processOne(context.Background())
		if err != nil || !worked {
			t.Fatalf("processOne %d = %v %v", i, worked, err)
		}
	}
	if len(fake.Sent) != 2 || fake.Sent[0].Text != "otp code" || fake.Sent[1].Text != "promo" {
		t.Fatalf("delivery order = %+v", fake.Sent)
	}
	// Token never appears in bot list or usage.
	out, err = q.botList(owner, nil)
	if err != nil || strings.Contains(string(out), testToken) {
		t.Fatalf("bot list leak = %s %v", out, err)
	}
	out, err = q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"sent_today":2`) {
		t.Fatalf("usage = %s %v", out, err)
	}
}

func TestQueueRetryAfterBlockedAndStarCap(t *testing.T) {
	fake := &FakeSender{Script: func(chatID string, attempt int) error {
		if chatID == "444" && attempt == 1 {
			return &telegramapi.APIError{Status: 429, RetryAfter: time.Second, Description: "slow down"}
		}
		if chatID == "555" {
			return &telegramapi.APIError{Status: 403, Blocked: true, Description: "bot was blocked"}
		}
		return nil
	}}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	send := func(chat, key string, paid bool) error {
		body := `{"bot_id":"` + botID + `","chat_id":"` + chat + `","text":"hi","idempotency_key":"` + key + `"`
		if paid {
			body += `,"paid_broadcast":true,"priority":"broadcast"`
		}
		body += `}`
		_, err := q.send(owner, []byte(body))
		return err
	}
	if err := send("444", "r1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := q.processOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	// Job is requeued with next_at about retry_after ahead, not sent.
	var doc jobDoc
	if err := q.jobs.FindOne(context.Background(), map[string]any{"idempotency_key": "r1"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Status != "queued" || time.Until(doc.NextAt) < 500*time.Millisecond {
		t.Fatalf("retry_after not honored: %+v", doc)
	}
	// Blocked chat: job ends blocked and requeue is refused.
	if err := send("555", "b1", false); err != nil {
		t.Fatal(err)
	}
	// Make the retry job not due so the blocked job is claimed.
	if _, err := q.processOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := send("555", "b2", false); err == nil {
		t.Fatal("send to blocked chat accepted")
	}
	// Star cap: 250 milli = 2 paid messages (100 each), third refused.
	if err := send("666", "s1", true); err != nil {
		t.Fatal(err)
	}
	if err := send("777", "s2", true); err != nil {
		t.Fatal(err)
	}
	if err := send("888", "s3", true); err == nil {
		t.Fatal("star cap not enforced")
	}
	// Cancel a queued job clears its text.
	out, err := q.send(owner, []byte(`{"bot_id":"`+botID+`","chat_id":"999","text":"later","idempotency_key":"c1"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	_ = json.Unmarshal(out, &resp)
	jobID := resp["job_id"].(string)
	out, err = q.cancel(owner, []byte(`{"job_id":"`+jobID+`"}`))
	if err != nil || !strings.Contains(string(out), `"status":"cancelled"`) {
		t.Fatalf("cancel = %s %v", out, err)
	}
	var cancelled jobDoc
	if err := q.jobs.FindOne(context.Background(), map[string]any{"job_id": jobID}).Decode(&cancelled); err != nil {
		t.Fatal(err)
	}
	if len(cancelled.SealedText) != 0 {
		t.Fatal("cancelled job kept sealed text")
	}
	_ = errors.New
}
