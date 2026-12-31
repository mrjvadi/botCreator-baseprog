package currency

import (
	"context"
	"testing"
	"time"
)

// TestSnapshotAgentNoPublishSuppressesEvents guards the fix for a live
// incident: coinmarketcap's first fetch changed all 5000 keys at once, and
// publishing that as one events.currency.updated message hit NATS's max
// payload ("nats: maximum payload exceeded"). noPublish lets a bulk source
// skip the publish step entirely while the store write still happens.
func TestSnapshotAgentNoPublishSuppressesEvents(t *testing.T) {
	store := newTestStore(t)
	health := newHealthTracker(store.rdb, nil, nil)

	var published []string
	fetch := func(ctx context.Context) (map[string]Quote, error) {
		return map[string]Quote{"x": {Key: "x", Price: 1}}, nil
	}

	a := &snapshotAgent{
		name: "test-fetcher", providerID: "test", fetch: fetch, store: store,
		interval: time.Minute, noPublish: true,
		publish: func(subject string, data []byte) error { published = append(published, subject); return nil },
		health:  health,
	}
	if err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(published) != 0 {
		t.Fatalf("expected no events published with noPublish set, got %v", published)
	}

	got, ok, err := store.Get(context.Background(), "x")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !ok {
		t.Fatal("expected the store write to still happen despite noPublish, got no record")
	}
	if got.Price != 1 {
		t.Fatalf("expected the store write to still happen despite noPublish, got %+v", got)
	}
}

func TestSnapshotAgentPublishesByDefault(t *testing.T) {
	store := newTestStore(t)
	health := newHealthTracker(store.rdb, nil, nil)

	var published []string
	fetch := func(ctx context.Context) (map[string]Quote, error) {
		return map[string]Quote{"y": {Key: "y", Price: 1}}, nil
	}

	a := &snapshotAgent{
		name: "test-fetcher", providerID: "test", fetch: fetch, store: store,
		interval: time.Minute,
		publish:  func(subject string, data []byte) error { published = append(published, subject); return nil },
		health:   health,
	}
	if err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(published) == 0 {
		t.Fatal("expected events to publish when noPublish is left at its zero value (false)")
	}
}
