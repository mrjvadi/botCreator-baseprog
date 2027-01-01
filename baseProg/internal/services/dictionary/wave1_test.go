package dictionary

import (
	"context"
	"errors"
	"testing"
	"time"

	"baseprog/internal/core"
)

func TestKnownHostProviderBases(t *testing.T) {
	if validProviderBaseURL("https://evil.example.com") {
		t.Fatal("unknown https host accepted")
	}
	if !validProviderBaseURL("https://en.wiktionary.org") || !validProviderBaseURL("https://api.dictionaryapi.dev/api/v2/entries") {
		t.Fatal("known hosts rejected")
	}
	if validProviderBaseURL("http://en.wiktionary.org") {
		t.Fatal("http known host accepted")
	}
	if !validProviderBaseURL("http://127.0.0.1:8080") {
		t.Fatal("loopback fixture rejected")
	}
}

// Provider failure is not a 404: a dead provider with no stored
// entry surfaces as unavailable, distinct from a real miss.
func TestProviderFailureIsNot404(t *testing.T) {
	dead := &fakeDictProvider{name: "mediawiki", err: errors.New("connection refused")}
	svc, _ := testService(t, []provider{dead})
	_, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err == nil || errors.Is(err, core.ErrNotFound) || !errors.Is(err, errProvidersUnavailable) {
		t.Fatalf("expected providers-unavailable, got %v", err)
	}
}

// A stale stored entry refreshes live; if the provider is dead the
// stale entry is still served.
func TestStaleEntryRefreshAndFallback(t *testing.T) {
	stale := catEntry("mediawiki", "noun", "old def")
	stale.UpdatedAt = time.Now().Add(-40 * 24 * time.Hour)
	fresh := &fakeDictProvider{name: "mediawiki", entries: map[string][]Entry{
		"en/cat": {catEntry("mediawiki", "noun", "new def")},
	}}
	svc, _ := testService(t, []provider{fresh})
	if _, err := svc.store.UpsertAll(context.Background(), map[string]Entry{stale.ID: stale}); err != nil {
		t.Fatal(err)
	}
	out, err := svc.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err != nil || fresh.calls != 1 {
		t.Fatalf("stale entry not refreshed: calls=%d err=%v", fresh.calls, err)
	}
	if got := string(out); !contains(got, "new def") {
		t.Fatalf("expected refreshed definition, got %s", got)
	}

	dead := &fakeDictProvider{name: "mediawiki", err: errors.New("down")}
	svc2, _ := testService(t, []provider{dead})
	if _, err := svc2.store.UpsertAll(context.Background(), map[string]Entry{stale.ID: stale}); err != nil {
		t.Fatal(err)
	}
	out, err = svc2.lookup(context.Background(), []byte(`{"word":"cat","language":"en"}`))
	if err != nil || !contains(string(out), "old def") {
		t.Fatalf("stale fallback failed: %s err=%v", out, err)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestEntryIDColonNoCollision(t *testing.T) {
	a := entryID("mediawiki", "en", "a:b", "noun")
	b := entryID("mediawiki", "en:a", "b", "noun")
	if a == b {
		t.Fatalf("colon collision: %s", a)
	}
	if entryID("mediawiki", "en", "cat", "noun") != "mediawiki:en:cat:noun" {
		t.Fatal("normal entry ID changed")
	}
}
