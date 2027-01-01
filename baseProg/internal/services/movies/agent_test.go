package movies

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeProvider struct {
	snapshot, changed          map[int64]Movie
	from, to                   time.Time
	snapshotCalls, changeCalls int
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) Snapshot(context.Context) (map[int64]Movie, []int64, error) {
	f.snapshotCalls++
	return f.snapshot, nil, nil
}
func (f *fakeProvider) Changed(_ context.Context, from, to time.Time) (map[int64]Movie, error) {
	f.changeCalls++
	f.from, f.to = from, to
	return f.changed, nil
}

func TestAgentPersistsCursorUsesOverlapAndBoundsEvent(t *testing.T) {
	store := newTestStore(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	large := strings.Repeat("x", 1<<20)
	movie := Movie{ID: 7, Title: "Fixture", Overview: large, CreditsJSON: large, Source: "tmdb"}
	provider := &fakeProvider{snapshot: map[int64]Movie{7: movie}, changed: map[int64]Movie{7: movie}}
	var payload []byte
	agent := &tmdbAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }, publish: func(_ string, b []byte) error { payload = append([]byte(nil), b...); return nil }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if provider.snapshotCalls != 1 || len(payload) > 10_000 || strings.Contains(string(payload), large[:100]) || strings.Contains(string(payload), "overview") {
		t.Fatalf("bad snapshot/event calls=%d bytes=%d", provider.snapshotCalls, len(payload))
	}
	payload = nil
	now = now.Add(6 * time.Hour)
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if provider.snapshotCalls != 2 || provider.changeCalls != 1 || !provider.from.Equal(time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC)) || !provider.to.Equal(now) {
		t.Fatalf("overlap from=%v to=%v calls=%d", provider.from, provider.to, provider.changeCalls)
	}
	if len(payload) != 0 {
		t.Fatalf("unchanged movie emitted event: %s", payload)
	}
}
