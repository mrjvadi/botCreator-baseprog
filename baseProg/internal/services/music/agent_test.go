package music

import (
	"context"
	"testing"
	"time"
)

type fakeProvider struct {
	batch    Batch
	calls    int
	from, to time.Time
}

func (f *fakeProvider) Name() string { return "fake" }
func (f *fakeProvider) FetchWindow(_ context.Context, from, to time.Time) (Batch, error) {
	f.calls++
	f.from, f.to = from, to
	return f.batch, nil
}

func TestAgentFirstRunBoundsWindowToOverlap(t *testing.T) {
	store := newTestStore(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	release := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture", Source: "musicbrainz"}
	provider := &fakeProvider{batch: Batch{Releases: map[string]Release{release.ID: release}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}}
	var payload []byte
	agent := &musicAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }, publish: func(_ string, b []byte) error { payload = append([]byte(nil), b...); return nil }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("expected 1 fetch call, got %d", provider.calls)
	}
	if !provider.from.Equal(now.Add(-48*time.Hour)) || !provider.to.Equal(now) {
		t.Fatalf("first-run window from=%v to=%v", provider.from, provider.to)
	}
	if len(payload) == 0 {
		t.Fatal("expected changed-release event on first run")
	}
	cursor, exists, err := store.Cursor(context.Background())
	if err != nil || !exists || !cursor.Equal(now) {
		t.Fatalf("cursor=%v exists=%v err=%v", cursor, exists, err)
	}
}

func TestAgentSecondRunUsesOverlapFromCursor(t *testing.T) {
	store := newTestStore(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	release := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture", Source: "musicbrainz"}
	provider := &fakeProvider{batch: Batch{Releases: map[string]Release{release.ID: release}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}}
	agent := &musicAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	now = now.Add(6 * time.Hour)
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if provider.calls != 2 {
		t.Fatalf("expected 2 fetch calls, got %d", provider.calls)
	}
	wantFrom := now.Add(-6 * time.Hour).Add(-48 * time.Hour)
	if !provider.from.Equal(wantFrom) || !provider.to.Equal(now) {
		t.Fatalf("second-run window from=%v want=%v to=%v", provider.from, wantFrom, provider.to)
	}
}

func TestAgentRestartResumesFromPersistedCursorAndIsIdempotent(t *testing.T) {
	store := newTestStore(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	release := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Fixture", Source: "musicbrainz"}
	provider := &fakeProvider{batch: Batch{Releases: map[string]Release{release.ID: release}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}}
	agent := &musicAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	// Simulate a restart: a brand-new agent value (as would happen after a
	// process restart) sharing the same persisted store must resume from the
	// cursor rather than re-walking history from "no cursor".
	var payload []byte
	restarted := &musicAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }, publish: func(_ string, b []byte) error { payload = append([]byte(nil), b...); return nil }}
	if err := restarted.Run(context.Background()); err != nil {
		t.Fatalf("restart Run: %v", err)
	}
	if !provider.from.Equal(now.Add(-48*time.Hour)) || !provider.to.Equal(now) {
		t.Fatalf("restart window from=%v to=%v", provider.from, provider.to)
	}
	// The batch content is unchanged, so re-upserting the same release must
	// not be reported as a change or re-published.
	if len(payload) != 0 {
		t.Fatalf("expected no changed-release event for idempotent re-fetch, got %s", payload)
	}
}

func TestAgentOnlyPublishesChangedReleases(t *testing.T) {
	store := newTestStore(t)
	now := time.Date(2026, 8, 6, 12, 0, 0, 0, time.UTC)
	unchanged := Release{ID: "11111111-1111-1111-1111-111111111111", Title: "Unchanged", Source: "musicbrainz"}
	if _, _, err := store.UpsertReleases(context.Background(), map[string]Release{unchanged.ID: unchanged}); err != nil {
		t.Fatal(err)
	}
	changedID := "22222222-2222-2222-2222-222222222222"
	changed := Release{ID: changedID, Title: "New Release", Source: "musicbrainz"}
	provider := &fakeProvider{batch: Batch{
		Releases:   map[string]Release{unchanged.ID: unchanged, changedID: changed},
		Recordings: map[string]Recording{},
		Artists:    map[string]Artist{},
	}}
	var payload []byte
	agent := &musicAgent{provider: provider, store: store, timeout: time.Second, overlap: 48 * time.Hour, now: func() time.Time { return now }, publish: func(_ string, b []byte) error { payload = append([]byte(nil), b...); return nil }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if payload == nil {
		t.Fatal("expected a publish for the changed release")
	}
	if containsID(payload, unchanged.ID) {
		t.Fatalf("unchanged release must not be published: %s", payload)
	}
	if !containsID(payload, changedID) {
		t.Fatalf("changed release must be published: %s", payload)
	}
}

func containsID(payload []byte, id string) bool {
	for i := 0; i+len(id) <= len(payload); i++ {
		if string(payload[i:i+len(id)]) == id {
			return true
		}
	}
	return false
}
