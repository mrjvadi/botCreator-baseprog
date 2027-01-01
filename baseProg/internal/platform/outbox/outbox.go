// Package outbox is the durable event outbox for catalog agents
// (E2-P1-07): a change event is written to Mongo with a unique
// event_id before the agent cursor advances, publish returns an ack
// error, and only an acked event is marked sent. Pending events relay
// again on the next cycle and after restart, so a failed publish or a
// crash after enqueue never loses the event silently.
package outbox

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/platform/diskcap"
	"baseprog/internal/platform/svcx"
)

type Event struct {
	ID        string    `bson:"_id"`
	Subject   string    `bson:"subject"`
	Payload   []byte    `bson:"payload"`
	Sent      bool      `bson:"sent"`
	Attempts  int       `bson:"attempts"`
	CreatedAt time.Time `bson:"created_at"`
	NextAt    time.Time `bson:"next_at"`
	SentAt    time.Time `bson:"sent_at,omitempty"`
	ExpiresAt time.Time `bson:"expires_at"`
}

// Envelope is the wire shape consumers receive: the unique event_id
// lets a consumer dedup at-least-once relay.
type Envelope struct {
	EventID string          `json:"event_id"`
	Subject string          `json:"subject"`
	Data    json.RawMessage `json:"data"`
}

type Box struct {
	coll    *mongo.Collection
	publish svcx.Publisher
	now     func() time.Time
}

func New(db *mongo.Database, service string, publish svcx.Publisher) *Box {
	if db == nil {
		return nil
	}
	return &Box{coll: db.Collection(service + "_outbox"), publish: publish, now: time.Now}
}

func (b *Box) EnsureIndexes(ctx context.Context) error {
	if b == nil {
		return nil
	}
	_, err := b.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "sent", Value: 1}, {Key: "next_at", Value: 1}}},
		{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
	})
	return err
}

// EventID is deterministic for one service+subject+payload so a
// re-run of the same cycle enqueues the same event, never a copy.
func EventID(service, subject string, payload []byte) string {
	h := sha256.Sum256(append([]byte(service+"\x00"+subject+"\x00"), payload...))
	return hex.EncodeToString(h[:])
}

// Enqueue writes the event durably (idempotent) and then relays
// pending events. It returns an error when the event could not be
// acked, so the caller must not advance its cursor past it.
func (b *Box) Enqueue(ctx context.Context, service, subject string, payload []byte) error {
	if b == nil {
		return fmt.Errorf("outbox: unavailable for %s", service)
	}
	now := b.now().UTC()
	ev := Event{
		ID: EventID(service, subject, payload), Subject: subject, Payload: payload,
		CreatedAt: now, NextAt: now, ExpiresAt: now.Add(30 * 24 * time.Hour),
	}
	if err := diskcap.CheckMongoCached(ctx, b.coll.Database(), int64(len(payload))+512); err != nil {
		return err
	}
	_, err := b.coll.UpdateOne(ctx, bson.M{"_id": ev.ID},
		bson.M{"$setOnInsert": ev}, options.UpdateOne().SetUpsert(true))
	if err != nil {
		return fmt.Errorf("outbox: enqueue %s: %w", subject, err)
	}
	if err := b.Relay(ctx); err != nil {
		return err
	}
	// Relay only sends due events; an event still pending (backoff
	// from an earlier failure, or no bus) is NOT acked, so Enqueue
	// must say so and the caller must not advance its cursor.
	var stored Event
	if err := b.coll.FindOne(ctx, bson.M{"_id": ev.ID}).Decode(&stored); err != nil {
		return fmt.Errorf("outbox: confirm %s: %w", subject, err)
	}
	if !stored.Sent {
		return fmt.Errorf("outbox: event %s pending, not acked", subject)
	}
	return nil
}

// Relay publishes every due pending event oldest first. A publish
// failure records the attempt with backoff and stops the relay so
// ordering is kept; the event stays pending for the next cycle.
func (b *Box) Relay(ctx context.Context) error {
	if b == nil {
		return fmt.Errorf("outbox: unavailable")
	}
	if b.publish == nil {
		// No bus configured: events stay durably pending, never
		// marked sent and never silently dropped.
		return nil
	}
	cur, err := b.coll.Find(ctx,
		bson.M{"sent": false, "next_at": bson.M{"$lte": b.now().UTC()}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(100))
	if err != nil {
		return fmt.Errorf("outbox: relay query: %w", err)
	}
	var events []Event
	if err := cur.All(ctx, &events); err != nil {
		return fmt.Errorf("outbox: relay decode: %w", err)
	}
	for _, ev := range events {
		wire, err := json.Marshal(Envelope{EventID: ev.ID, Subject: ev.Subject, Data: ev.Payload})
		if err != nil {
			return fmt.Errorf("outbox: envelope %s: %w", ev.ID, err)
		}
		if err := b.publish(ev.Subject, wire); err != nil {
			backoff := time.Duration(1<<min(ev.Attempts, 6)) * time.Second
			_, _ = b.coll.UpdateOne(ctx, bson.M{"_id": ev.ID}, bson.M{
				"$inc": bson.M{"attempts": 1},
				"$set": bson.M{"next_at": b.now().UTC().Add(backoff)},
			})
			return fmt.Errorf("outbox: publish %s not acked: %w", ev.Subject, err)
		}
		if _, err := b.coll.UpdateOne(ctx, bson.M{"_id": ev.ID}, bson.M{
			"$set": bson.M{"sent": true, "sent_at": b.now().UTC()},
			"$inc": bson.M{"attempts": 1},
		}); err != nil {
			return fmt.Errorf("outbox: mark sent %s: %w", ev.ID, err)
		}
	}
	return nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
