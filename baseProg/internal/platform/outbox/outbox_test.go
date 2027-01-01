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
