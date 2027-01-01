package fortune

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"baseprog/internal/core"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	store := newTestStore(t)
	items := map[string]Fortune{}
	for i := 1; i <= 5; i++ {
		title := fmt.Sprintf("%d", i)
		f := fixtureFortune(i, title, []string{"بیت اول غزل " + title, "بیت دوم غزل " + title})
		items[f.ID] = f
	}
	ctx := context.Background()
	if _, _, err := store.UpsertAll(ctx, items); err != nil {
		t.Fatalf("seed UpsertAll: %v", err)
	}
	return &Service{
		store: store,
		cache: newTestCache(t),
		loc:   loadTehranLocation("Asia/Tehran"),
		now:   time.Now,
	}
}

func TestHafezReturnsDisclaimerAndMethod(t *testing.T) {
	svc := newTestService(t)
	out, err := svc.hafez(context.Background(), nil)
	if err != nil {
		t.Fatalf("hafez: %v", err)
	}
	var f Fortune
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if f.Disclaimer != Disclaimer {
		t.Fatalf("expected the mandatory disclaimer, got %q", f.Disclaimer)
	}
	if f.Method != "random" {
		t.Fatalf("expected method=random, got %q", f.Method)
	}
	if f.SelectedAt == "" {
		t.Fatalf("expected selected_at to be set")
	}
	if f.Source != "ganjoor" || f.SourceURL == "" || f.License == "" {
		t.Fatalf("expected provenance fields to be populated: %+v", f)
	}
	if len(f.Verses) == 0 {
		t.Fatalf("expected non-empty verses")
	}
}

func TestHafezEmptyCorpusReturnsNotFound(t *testing.T) {
	svc := &Service{store: newTestStore(t), cache: newTestCache(t), loc: loadTehranLocation("Asia/Tehran"), now: time.Now}
	_, err := svc.hafez(context.Background(), nil)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for an empty corpus, got %v", err)
	}
}

func TestDailySameSeedSameDateIsDeterministic(t *testing.T) {
	fixed := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	svc := newTestService(t)
	svc.now = func() time.Time { return fixed }

	req, _ := json.Marshal(dailyRequest{Seed: "anon-client-1"})
	out1, err := svc.daily(context.Background(), req)
	if err != nil {
		t.Fatalf("daily: %v", err)
	}
	out2, err := svc.daily(context.Background(), req)
	if err != nil {
		t.Fatalf("daily (repeat): %v", err)
	}
	var f1, f2 Fortune
	json.Unmarshal(out1, &f1)
	json.Unmarshal(out2, &f2)
	if f1.ID != f2.ID {
		t.Fatalf("expected the same seed+date to return the same ghazal, got %q vs %q", f1.ID, f2.ID)
	}
	if f1.Method != "daily" || f1.Date == "" {
		t.Fatalf("expected method=daily with a date set, got method=%q date=%q", f1.Method, f1.Date)
	}
	if f1.Disclaimer != Disclaimer {
		t.Fatalf("expected the mandatory disclaimer on daily too, got %q", f1.Disclaimer)
	}
}

func TestDailyEmptySeedIsValid(t *testing.T) {
	svc := newTestService(t)
	out, err := svc.daily(context.Background(), nil)
	if err != nil {
		t.Fatalf("daily with no body: %v", err)
	}
	var f Fortune
	json.Unmarshal(out, &f)
	if f.Disclaimer != Disclaimer {
		t.Fatalf("expected disclaimer even with an empty seed")
	}
}

func TestDailyRejectsOverlongSeed(t *testing.T) {
	svc := newTestService(t)
	huge := make([]byte, maxSeedLen+10)
	for i := range huge {
		huge[i] = 'x'
	}
	req, _ := json.Marshal(dailyRequest{Seed: string(huge)})
	_, err := svc.daily(context.Background(), req)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for an overlong seed, got %v", err)
	}
}

func TestDailyRejectsInvalidJSON(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.daily(context.Background(), []byte("{not json"))
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for invalid json, got %v", err)
	}
}

func TestItemMissingIDIsBadRequest(t *testing.T) {
	svc := newTestService(t)
	_, err := svc.item(context.Background(), nil)
	if !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("expected ErrBadRequest for a missing id, got %v", err)
	}
}

func TestItemUnknownIDIsNotFound(t *testing.T) {
	svc := newTestService(t)
	req, _ := json.Marshal(map[string]string{"id": "does-not-exist"})
	_, err := svc.item(context.Background(), req)
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for an unknown id, got %v", err)
	}
}

func TestItemReturnsDisclaimerAndCachesResponse(t *testing.T) {
	svc := newTestService(t)
	ctx := context.Background()
	req, _ := json.Marshal(map[string]string{"id": "ganjoor-1"})

	out, err := svc.item(ctx, req)
	if err != nil {
		t.Fatalf("item: %v", err)
	}
	var f Fortune
	json.Unmarshal(out, &f)
	if f.Disclaimer != Disclaimer {
		t.Fatalf("expected disclaimer on item response, got %q", f.Disclaimer)
	}
	if f.Interpretation != nil {
		t.Fatalf("expected no fabricated interpretation, got %+v", f.Interpretation)
	}

	cached, err := svc.cache.Get(ctx, "fortune:item:ganjoor-1").Bytes()
	if err != nil {
		t.Fatalf("expected the item response to be cached: %v", err)
	}
	if string(cached) != string(out) {
		t.Fatalf("cached value doesn't match the returned response")
	}
}

func TestAboutIncludesDisclaimerSourceAndCount(t *testing.T) {
	svc := newTestService(t)
	out, err := svc.about(context.Background(), nil)
	if err != nil {
		t.Fatalf("about: %v", err)
	}
	var resp aboutResponse
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if resp.Disclaimer != Disclaimer {
		t.Fatalf("expected disclaimer in about response")
	}
	if resp.Source != "ganjoor" || resp.SourceURL == "" || resp.License == "" {
		t.Fatalf("expected provenance in about response: %+v", resp)
	}
	if resp.GhazalCount != 5 {
		t.Fatalf("expected ghazal_count=5, got %d", resp.GhazalCount)
	}
	if resp.InterpretationNote == "" {
		t.Fatalf("expected an explanatory note about the absent interpretation feature")
	}
}
