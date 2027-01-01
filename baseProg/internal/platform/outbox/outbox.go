// Package outbox is the durable event outbox for catalog agents
// (E2-P1-07, NEWS-16 round-2 amendment): a change event is written to
// Mongo with a fresh unique event_id before the agent cursor
// advances, publish returns an ack error, and only an acked event is
// marked sent. Each separate sync is a separate event even when its
// payload is identical to an already-sent event (a deletion-only
// sync publishing {} twice publishes twice); only a still-pending
// identical event is reused, so a retry never duplicates a pending
// event and never suppresses a new one. Relay never stops at the
// first poison event: failures record attempts with backoff, healthy
// due events still relay, and after MaxAttempts an event becomes
// dead-letter, is kept, and is skipped by later relays. Sent and
// dead documents are capped by the expires_at TTL index, which the
// service wiring creates through EnsureIndexes.
package outbox

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/platform/diskcap"
	"baseprog/internal/platform/svcx"
)

// MaxAttempts caps relay attempts before an event becomes
// dead-letter. The dead document is kept (bounded by TTL), never
// deleted by relay, so the loss is visible and auditable.
const MaxAttempts = 20

// retention bounds sent and dead documents through the TTL index.
const retention = 30 * 24 * time.Hour

type Event struct {
	ID          string    `bson:"_id"`
	Subject     string    `bson:"subject"`
	Payload     []byte    `bson:"payload"`
	PayloadHash string    `bson:"payload_hash"`
	Sent        bool      `bson:"sent"`
	Dead        bool      `bson:"dead"`
	Attempts    int       `bson:"attempts"`
	LastError   string    `bson:"last_error,omitempty"`
	CreatedAt   time.Time `bson:"created_at"`
	NextAt      time.Time `bson:"next_at"`
	SentAt      time.Time `bson:"sent_at,omitempty"`
	ExpiresAt   time.Time `bson:"expires_at"`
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

// EnsureIndexes creates the relay index, the pending-payload unique
// partial index (one pending copy of an identical payload; sent and
// dead documents never block a new event) and the expires_at TTL
// index that caps sent and dead documents. The service wiring calls
// it for every outbox; an uncalled EnsureIndexes is a defect.
func (b *Box) EnsureIndexes(ctx context.Context) error {
	if b == nil {
		return nil
	}
	_, err := b.coll.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "sent", Value: 1}, {Key: "dead", Value: 1}, {Key: "next_at", Value: 1}},
			Options: options.Index().SetName("outbox_relay")},
		{Keys: bson.D{{Key: "subject", Value: 1}, {Key: "payload_hash", Value: 1}},
			Options: options.Index().SetName("outbox_pending_payload_unique").SetUnique(true).
				SetPartialFilterExpression(bson.M{"sent": false, "dead": false})},
		{Keys: bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetName("outbox_expires_ttl").SetExpireAfterSeconds(0)},
	})
	return err
}

// PayloadHash identifies an identical payload for pending reuse only;
// it is never the event identity of a sent event.
func PayloadHash(service, subject string, payload []byte) string {
	h := sha256.Sum256(append([]byte(service+"\x00"+subject+"\x00"), payload...))
	return hex.EncodeToString(h[:])
}

// EventID is kept for compatibility: it is the payload hash, not a
// durable event identity. New events get a fresh random id.
func EventID(service, subject string, payload []byte) string {
	return PayloadHash(service, subject, payload)
}

func newEventID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw[:]), nil
}

func (b *Box) findPending(ctx context.Context, subject, hash string) (Event, bool, error) {
	var ev Event
	err := b.coll.FindOne(ctx, bson.M{
		"subject": subject, "payload_hash": hash,
		"sent": false, "dead": bson.M{"$ne": true},
	}).Decode(&ev)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Event{}, false, nil
	}
	if err != nil {
		return Event{}, false, err
	}
	return ev, true, nil
}

// Enqueue writes the event durably and then relays pending events.
// A still-pending identical event is reused (retry of the same
// unacked sync); an identical payload whose earlier event is sent
// or dead is a new event with a fresh id, so a separate sync always
// publishes separately. It returns an error when this event could
// not be acked, so the caller must not advance its cursor past it.
func (b *Box) Enqueue(ctx context.Context, service, subject string, payload []byte) error {
	if b == nil {
		return fmt.Errorf("outbox: unavailable for %s", service)
	}
	if !json.Valid(payload) {
		return fmt.Errorf("outbox: payload for %s is not valid JSON", subject)
	}
	hash := PayloadHash(service, subject, payload)
	ev, found, err := b.findPending(ctx, subject, hash)
	if err != nil {
		return fmt.Errorf("outbox: pending lookup %s: %w", subject, err)
	}
	if !found {
		now := b.now().UTC()
		id, err := newEventID()
		if err != nil {
			return fmt.Errorf("outbox: event id: %w", err)
		}
		ev = Event{
			ID: id, Subject: subject, Payload: payload, PayloadHash: hash,
			CreatedAt: now, NextAt: now, ExpiresAt: now.Add(retention),
		}
		if err := diskcap.CheckMongoCached(ctx, b.coll.Database(), int64(len(payload))+512); err != nil {
			return err
		}
		if _, err := b.coll.InsertOne(ctx, ev); err != nil {
			if !mongo.IsDuplicateKeyError(err) {
				return fmt.Errorf("outbox: enqueue %s: %w", subject, err)
			}
			// A concurrent enqueue of the same pending payload won
			// the unique partial index; reuse its event.
			pending, ok, ferr := b.findPending(ctx, subject, hash)
			if ferr != nil || !ok {
				return fmt.Errorf("outbox: enqueue %s: %w", subject, err)
			}
			ev = pending
		}
	}
	// Relay failures of other (poison) events never fail this
	// enqueue: only this event's own ack decides the cursor.
	_ = b.Relay(ctx)
	var stored Event
	if err := b.coll.FindOne(ctx, bson.M{"_id": ev.ID}).Decode(&stored); err != nil {
		return fmt.Errorf("outbox: confirm %s: %w", subject, err)
	}
	if stored.Dead {
		return fmt.Errorf("outbox: event %s dead-letter after %d attempts: %s", subject, stored.Attempts, stored.LastError)
	}
	if !stored.Sent {
		return fmt.Errorf("outbox: event %s pending, not acked", subject)
	}
	return nil
}

// recordFailure counts one failed attempt with backoff and moves
// the event to dead-letter at the cap. The document is kept.
func (b *Box) recordFailure(ctx context.Context, ev Event, cause error) {
	attempts := ev.Attempts + 1
	backoff := time.Duration(1<<min(ev.Attempts, 6)) * time.Second
	set := bson.M{
		"next_at":    b.now().UTC().Add(backoff),
		"last_error": cause.Error(),
	}
	if attempts >= MaxAttempts {
		set["dead"] = true
	}
	_, _ = b.coll.UpdateOne(ctx, bson.M{"_id": ev.ID}, bson.M{
		"$inc": bson.M{"attempts": 1},
		"$set": set,
	})
}

// Relay publishes every due pending event oldest first. A poison
// event (non-JSON payload, failed publish) never blocks the healthy
// events behind it: its attempt is recorded and relay continues.
// The returned error summarizes failures for logging; callers that
// fetch fresh data must log it and continue, never abort the cycle.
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
		bson.M{"sent": false, "dead": bson.M{"$ne": true}, "next_at": bson.M{"$lte": b.now().UTC()}},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(100))
	if err != nil {
		return fmt.Errorf("outbox: relay query: %w", err)
	}
	var events []Event
	if err := cur.All(ctx, &events); err != nil {
		return fmt.Errorf("outbox: relay decode: %w", err)
	}
	var failures []error
	for _, ev := range events {
		if !json.Valid(ev.Payload) {
			cause := fmt.Errorf("outbox: payload of %s is not valid JSON", ev.ID)
			b.recordFailure(ctx, ev, cause)
			failures = append(failures, cause)
			continue
		}
		wire, err := json.Marshal(Envelope{EventID: ev.ID, Subject: ev.Subject, Data: ev.Payload})
		if err != nil {
			b.recordFailure(ctx, ev, err)
			failures = append(failures, fmt.Errorf("outbox: envelope %s: %w", ev.ID, err))
			continue
		}
		if err := b.publish(ev.Subject, wire); err != nil {
			b.recordFailure(ctx, ev, err)
			failures = append(failures, fmt.Errorf("outbox: publish %s not acked: %w", ev.Subject, err))
			continue
		}
		if _, err := b.coll.UpdateOne(ctx, bson.M{"_id": ev.ID}, bson.M{
			"$set": bson.M{"sent": true, "sent_at": b.now().UTC(), "expires_at": b.now().UTC().Add(retention)},
			"$inc": bson.M{"attempts": 1},
		}); err != nil {
			failures = append(failures, fmt.Errorf("outbox: mark sent %s: %w", ev.ID, err))
			continue
		}
	}
	return errors.Join(failures...)
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
