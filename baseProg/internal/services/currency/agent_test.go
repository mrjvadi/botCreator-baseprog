package currency

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestSnapshotAgentBulkPublishIsChunked: a bulk source changing
// thousands of keys publishes in bounded chunks instead of one giant
// message or silence (B2-P1-03 coinmarketcap, B2-P1-13).
func TestSnapshotAgentBulkPublishIsChunked(t *testing.T) {
	store := newTestStore(t)
	health := newHealthTracker(store.rdb, nil, nil)
	var sizes []int
	fetch := func(ctx context.Context) (map[string]Quote, error) {
		out := map[string]Quote{}
		for i := 0; i < 5000; i++ {
			key := "bulk_" + itoa(i)
			out[key] = Quote{Key: key, Price: 1}
		}
		return out, nil
	}
	a := &snapshotAgent{
		name: "test-fetcher", providerID: "test", fetch: fetch, store: store,
		interval: time.Minute,
		publish: func(subject string, data []byte) error {
			var m map[string]Quote
			if subject == subjectRawUpdated {
				if err := json.Unmarshal(data, &m); err == nil {
					sizes = append(sizes, len(m))
				}
			}
			return nil
		},
		health: health,
	}
	if err := a.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	total := 0
	for _, n := range sizes {
		if n > maxQuotesPerPublish {
			t.Fatalf("chunk size %d exceeds cap %d", n, maxQuotesPerPublish)
		}
		total += n
	}
	if total != 5000 {
		t.Fatalf("published %d quotes in %d chunks, want 5000", total, len(sizes))
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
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
		t.Fatal("expected events to publish by default")
	}
}
