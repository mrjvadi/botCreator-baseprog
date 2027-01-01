package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/telegramapi"
)

// Round 2 (checkpoint 104 blocker 1): sender construction
// refuses every Bot API base except https://api.telegram.org
// or a registered internal http host, and a refused sender
// never touches the network with a consumer token.
func TestWave1Round2SenderHostGate(t *testing.T) {
	mk := func(base string) *queue {
		return newQueue(Config{TelegramConfig: platformconfig.TelegramConfig{
			QueueEnabled: true, SenderMode: "botapi", APIBaseURL: base,
			DailyUnitCap: 1000, DailyStarCapMilli: 100000,
			MaxQueuePerOwner: 100, MaxBotsPerOwner: 10, JobRetentionDays: 7,
		}})
	}
	for _, base := range []string{
		"https://evil.example", "http://evil.example:8080",
		"http://169.254.169.254", "https://user:pass@api.telegram.org",
		"https://api.telegram.org.evil.example",
	} {
		q := mk(base)
		if _, ok := q.sender.(refusedSender); !ok {
			t.Fatalf("base %q built sender %T, want refusedSender", base, q.sender)
		}
		err := q.sender.Send(context.Background(), testToken, "111", "hi", "")
		if err == nil || strings.Contains(err.Error(), testToken) {
			t.Fatalf("refused sender err = %v", err)
		}
	}
	for _, base := range []string{
		"https://api.telegram.org", "http://telegram-bot-api:8081",
		"http://127.0.0.1:8081", "",
	} {
		if _, ok := mk(base).sender.(*botAPISender); !ok {
			t.Fatalf("base %q did not build botAPISender", base)
		}
	}
}

// Round 2 (checkpoint 104 blocker 2): 10 concurrent sends with
// one idempotency key create exactly 1 job, charge the daily
// unit quota once for the send (plus 1 for bot registration)
// and 100 milli-stars once; every caller gets the same job and
// nobody gets a cap error.
func TestWave1Round2ConcurrentIdempotencyChargesOnce(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	body := `{"bot_id":"` + botID + `","chat_id":"111","text":"promo",` +
		`"priority":"broadcast","paid_broadcast":true,"idempotency_key":"same-key"}`
	const n = 10
	outs := make([][]byte, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			outs[i], errs[i] = q.send(owner, []byte(body))
		}(i)
	}
	wg.Wait()
	jobIDs := map[string]int{}
	replays := 0
	for i := 0; i < n; i++ {
		if errs[i] != nil {
			t.Fatalf("concurrent send %d err = %v (out %s)", i, errs[i], outs[i])
		}
		var resp map[string]any
		if json.Unmarshal(outs[i], &resp) != nil {
			t.Fatalf("send %d out = %s", i, outs[i])
		}
		jobIDs[resp["job_id"].(string)]++
		if resp["replay"] == true {
			replays++
		}
	}
	if len(jobIDs) != 1 || replays != n-1 {
		t.Fatalf("jobIDs=%v replays=%d, want 1 job and %d replays", jobIDs, replays, n-1)
	}
	count, err := q.jobs.CountDocuments(context.Background(), bson.M{})
	if err != nil || count != 1 {
		t.Fatalf("jobs = %d %v, want 1", count, err)
	}
	out, err := q.usage(owner, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"daily_units_used":2`) {
		t.Fatalf("usage = %s, want daily_units_used 2 (1 register + 1 send)", out)
	}
	if got := q.starsUsed(context.Background(), "proj/key1"); got != 100 {
		t.Fatalf("stars charged = %d milli, want exactly 100", got)
	}
	if _, err := q.send(owner, []byte(body)); err != nil {
		t.Fatal(err)
	}
	out, err = q.usage(owner, nil)
	if err != nil || !strings.Contains(string(out), `"daily_units_used":2`) {
		t.Fatalf("after replay usage = %s %v", out, err)
	}
	if got := q.starsUsed(context.Background(), "proj/key1"); got != 100 {
		t.Fatalf("after replay stars = %d, want 100", got)
	}
}

// A job that always fails is sent exactly maxJobAttempts (5)
// times, and retry_after holds every chat of the same bot.
func TestWave1Round2AttemptsAndBotWideRetryAfter(t *testing.T) {
	attempts := 0
	fake := &FakeSender{Script: func(chatID string, attempt int) error {
		if chatID == "444" {
			attempts++
			return errors.New("boom")
		}
		if chatID == "555" && attempt == 1 {
			return &telegramapi.APIError{Status: 429, RetryAfter: time.Minute, Description: "slow down"}
		}
		return nil
	}}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	botID := registerBot(t, q, owner)
	send := func(chat, key string) {
		t.Helper()
		body := `{"bot_id":"` + botID + `","chat_id":"` + chat +
			`","text":"hi","idempotency_key":"` + key + `"}`
		if _, err := q.send(owner, []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	send("444", "always-fails")
	for i := 0; i < 10; i++ {
		_, _ = q.jobs.UpdateOne(context.Background(),
			bson.M{"idempotency_key": "always-fails", "status": "queued"},
			bson.M{"$set": bson.M{"next_at": time.Now().Add(-time.Second)}})
		q.mu.Lock()
		q.lastChat = map[string]time.Time{}
		q.mu.Unlock()
		worked, err := q.processOne(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	if attempts != maxJobAttempts {
		t.Fatalf("always-failing job sent %d times, want exactly %d", attempts, maxJobAttempts)
	}
	var doc jobDoc
	if err := q.jobs.FindOne(context.Background(),
		bson.M{"idempotency_key": "always-fails"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Status != "failed" || doc.Attempts != maxJobAttempts {
		t.Fatalf("terminal job = status %s attempts %d", doc.Status, doc.Attempts)
	}
	send("555", "retry-bot")
	if _, err := q.processOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	send("666", "other-chat")
	if _, err := q.processOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, sent := range fake.Sent {
		if sent.ChatID == "666" {
			t.Fatal("other chat of same bot sent during retry_after")
		}
	}
	if err := q.jobs.FindOne(context.Background(),
		bson.M{"idempotency_key": "other-chat"}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Status != "queued" || doc.Attempts != 0 ||
		time.Until(doc.NextAt) < 30*time.Second {
		t.Fatalf("held job = status %s attempts %d next_at %v", doc.Status, doc.Attempts, doc.NextAt)
	}
}

// Bot count per owner is capped and bot/blocked/terminal-job
// records count in the disk estimate.
func TestWave1Round2BotCapAndDiskEstimate(t *testing.T) {
	fake := &FakeSender{}
	q := testQueue(t, fake)
	if q.jobs == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	q.cfg.MaxBotsPerOwner = 2
	owner := ctxFor("proj", "key1")
	registerBot(t, q, owner)
	registerBot(t, q, owner)
	_, err := q.botRegister(owner, []byte(`{"bot_token":"`+testToken+`"}`))
	if err == nil || !strings.Contains(err.Error(), "bot_cap_exceeded") {
		t.Fatalf("third bot err = %v, want bot_cap_exceeded", err)
	}
	if _, err := q.blocked.InsertOne(context.Background(), bson.M{
		"bot_id": "b", "chat_id": "1", "expires_at": time.Now().AddDate(0, 0, 90),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.jobs.InsertOne(context.Background(), bson.M{
		"job_id": "terminal", "owner_instance": "proj/key1", "status": "sent",
		"idempotency_key": "done", "expires_at": time.Now().AddDate(0, 0, 7),
	}); err != nil {
		t.Fatal(err)
	}
	used, err := q.diskEstimate(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := int64(2*botRecordBytes + blockedRecordBytes + jobRecordBytes)
	if used != want {
		t.Fatalf("disk estimate = %d, want %d", used, want)
	}
}
