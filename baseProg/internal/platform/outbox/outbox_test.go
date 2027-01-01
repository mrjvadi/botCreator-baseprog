package outbox

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func testDB(t *testing.T) *mongo.Database {
	t.Helper()
	url := os.Getenv("MONGO_TEST_URL")
	if url == "" {
		url = "mongodb://127.0.0.1:27018"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	client, err := mongo.Connect(options.Client().ApplyURI(url))
	if err != nil {
		t.Skipf("mongo not reachable: %v", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		t.Skipf("mongo not reachable: %v", err)
	}
	db := client.Database("outbox_wave2_test")
	t.Cleanup(func() { _ = db.Drop(context.Background()) })
	return db
}

func TestWave2OutboxAckRelayAndDedup(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	fail := true
	var sent [][]byte
	box := New(db, "movies", func(subject string, data []byte) error {
		if fail {
			return errors.New("bus down")
		}
		sent = append(sent, data)
		return nil
	})
	if err := box.Enqueue(ctx, "movies", "events.movies.updated", []byte(`{"1":{}}`)); err == nil {
		t.Fatal("enqueue with failing publish must report not-acked")
	}
	// Same payload re-enqueued: same event_id, still one document.
	if err := box.Enqueue(ctx, "movies", "events.movies.updated", []byte(`{"1":{}}`)); err == nil {
		t.Fatal("second enqueue must still report not-acked")
	}
	n, err := db.Collection("movies_outbox").CountDocuments(ctx, bson.M{})
	if err != nil || n != 1 {
		t.Fatalf("outbox docs=%d err=%v, want 1", n, err)
	}
	// Relay after restart (new Box, publish healthy, backoff elapsed
	// by rewinding next_at) delivers exactly once and marks sent.
	_, _ = db.Collection("movies_outbox").UpdateMany(ctx, bson.M{}, bson.M{"$set": bson.M{"next_at": time.Now().Add(-time.Hour)}})
	fail = false
	box2 := New(db, "movies", box.publish)
	if err := box2.Relay(ctx); err != nil {
		t.Fatalf("relay: %v", err)
	}
	if len(sent) != 1 {
		t.Fatalf("sent %d events, want 1", len(sent))
	}
	var ev Event
	if err := db.Collection("movies_outbox").FindOne(ctx, bson.M{}).Decode(&ev); err != nil || !ev.Sent || ev.Attempts < 2 {
		t.Fatalf("event after relay: %+v %v", ev, err)
	}
	raw, _ := bson.Marshal(ev)
	t.Logf("outbox event document bytes=%d payload=%d", len(raw), len(ev.Payload))
}

// Checkpoint 96 probe: two separate syncs with identical payload
// (deletion-only {}) publish twice; the second is never suppressed
// by the already-sent first event.
func TestRound2DuplicatePayloadSeparateEvents(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	var sent [][]byte
	box := New(db, "fortune", func(subject string, data []byte) error {
		sent = append(sent, data)
		return nil
	})
	if err := box.EnsureIndexes(ctx); err != nil {
		t.Fatalf("ensure indexes: %v", err)
	}
	for i := 0; i < 2; i++ {
		if err := box.Enqueue(ctx, "fortune", "events.fortune.updated", []byte(`{}`)); err != nil {
			t.Fatalf("enqueue %d: %v", i, err)
		}
	}
	if len(sent) != 2 {
		t.Fatalf("published %d events, want 2 separate syncs", len(sent))
	}
	n, err := db.Collection("fortune_outbox").CountDocuments(ctx, bson.M{"sent": true})
	if err != nil || n != 2 {
		t.Fatalf("sent docs=%d err=%v, want 2", n, err)
	}
	// Indexes: relay, pending unique partial and expires TTL exist.
	cur, err := db.Collection("fortune_outbox").Indexes().List(ctx)
	if err != nil {
		t.Fatalf("list indexes: %v", err)
	}
	var idx []bson.M
	if err := cur.All(ctx, &idx); err != nil {
		t.Fatalf("decode indexes: %v", err)
	}
	names := map[string]bool{}
	ttl := false
	for _, ix := range idx {
		if name, ok := ix["name"].(string); ok {
			names[name] = true
		}
		if _, ok := ix["expireAfterSeconds"]; ok {
			ttl = true
		}
	}
	for _, want := range []string{"outbox_relay", "outbox_pending_payload_unique", "outbox_expires_ttl"} {
		if !names[want] {
			t.Fatalf("index %s missing in %v", want, names)
		}
	}
	if !ttl {
		t.Fatal("expires_at TTL index missing")
	}
}

// Checkpoint 96 probe: a poison (non-JSON) event never blocks the
// healthy event behind it, and after the attempt cap it becomes
// dead-letter, is kept, and is skipped by later relays.
func TestRound2PoisonRelayContinuesAndDeadLetters(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	coll := db.Collection("jokes_outbox")
	now := time.Now().UTC()
	poison := Event{ID: "poison", Subject: "events.jokes.updated", Payload: []byte("not-json"),
		CreatedAt: now.Add(-time.Hour), NextAt: now.Add(-time.Hour), ExpiresAt: now.Add(24 * time.Hour)}
	if _, err := coll.InsertOne(ctx, poison); err != nil {
		t.Fatalf("insert poison: %v", err)
	}
	var sent [][]byte
	box := New(db, "jokes", func(subject string, data []byte) error {
		sent = append(sent, data)
		return nil
	})
	if err := box.Enqueue(ctx, "jokes", "events.jokes.updated", []byte(`{"ok":true}`)); err != nil {
		t.Fatalf("healthy enqueue behind poison: %v", err)
	}
	if len(sent) != 1 {
		t.Fatalf("healthy event published %d times, want 1", len(sent))
	}
	var stored Event
	if err := coll.FindOne(ctx, bson.M{"_id": "poison"}).Decode(&stored); err != nil || stored.Attempts != 1 || stored.Dead {
		t.Fatalf("poison after 1 relay: %+v %v", stored, err)
	}
	// Drive it to the cap: rewind next_at and relay repeatedly.
	for i := 0; i < MaxAttempts; i++ {
		_, _ = coll.UpdateOne(ctx, bson.M{"_id": "poison"}, bson.M{"$set": bson.M{"next_at": time.Now().Add(-time.Hour)}})
		_ = box.Relay(ctx)
	}
	if err := coll.FindOne(ctx, bson.M{"_id": "poison"}).Decode(&stored); err != nil {
		t.Fatalf("dead-letter document must be kept: %v", err)
	}
	if !stored.Dead || stored.Attempts < MaxAttempts {
		t.Fatalf("poison not dead-lettered: %+v", stored)
	}
	attempts := stored.Attempts
	_, _ = coll.UpdateOne(ctx, bson.M{"_id": "poison"}, bson.M{"$set": bson.M{"next_at": time.Now().Add(-time.Hour)}})
	if err := box.Relay(ctx); err != nil {
		t.Fatalf("relay with only dead-letter must be clean: %v", err)
	}
	if err := coll.FindOne(ctx, bson.M{"_id": "poison"}).Decode(&stored); err != nil || stored.Attempts != attempts {
		t.Fatalf("dead-letter retried: %+v %v", stored, err)
	}
}
