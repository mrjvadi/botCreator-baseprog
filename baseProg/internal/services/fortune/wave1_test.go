package fortune

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestWave1OrderSwapDoesNotLock(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	a := fixtureFortune(1, "1", []string{"a"})
	b := fixtureFortune(2, "2", []string{"b"})
	if _, _, err := store.UpsertAll(ctx, map[string]Fortune{a.ID: a, b.ID: b}); err != nil {
		t.Fatal(err)
	}
	a.Order, b.Order = 2, 1
	changed, _, err := store.UpsertAll(ctx, map[string]Fortune{a.ID: a, b.ID: b})
	if err != nil {
		t.Fatalf("order swap locked sync: %v", err)
	}
	if len(changed) != 2 {
		t.Fatalf("order-only change not detected: %v", changed)
	}
	all, err := store.All(ctx)
	if err != nil || len(all) != 2 || all[0].ID != b.ID {
		t.Fatalf("all after swap: %v %v", all, err)
	}
}

func TestWave1DailySnapshotStableMidDay(t *testing.T) {
	store := newTestStore(t)
	ctx := context.Background()
	items := map[string]Fortune{}
	for i := 1; i <= 5; i++ {
		f := fixtureFortune(i, fmt.Sprint(i), []string{fmt.Sprintf("verse %d", i)})
		items[f.ID] = f
	}
	if _, _, err := store.UpsertAll(ctx, items); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	s := &Service{store: store, loc: loadTehranLocation("Asia/Tehran"), now: func() time.Time { return now }}
	first, err := s.daily(ctx, []byte(`{"seed":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	// Corpus changes mid-day: daily must not move.
	extra := fixtureFortune(6, "6", []string{"new"})
	items[extra.ID] = extra
	if _, _, err := store.UpsertAll(ctx, items); err != nil {
		t.Fatal(err)
	}
	second, err := s.daily(ctx, []byte(`{"seed":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatalf("daily changed mid-day:\n%s\n%s", first, second)
	}
}

func TestWave1GanjoorPartialAndSourceURL(t *testing.T) {
	if validGanjoorURL("/hafez/ghazal/sh1") == "" {
		t.Fatal("valid ganjoor path rejected")
	}
	for _, bad := range []string{"@evil.com/x", "//evil.com/x", "https://evil.com/x"} {
		if validGanjoorURL(bad) != "" {
			t.Fatalf("bad fullUrl accepted %q", bad)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/cat/") {
			_, _ = w.Write([]byte(`{"cat":{"poems":[{"id":1,"title":"a"},{"id":2,"title":"b"}]}}`))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/1") {
			_, _ = w.Write([]byte(`{"id":1,"title":"a","fullUrl":"/hafez/ghazal/sh1","verses":[{"vOrder":1,"text":"x"}]}`))
			return
		}
		w.WriteHeader(500)
	}))
	defer server.Close()
	c := &ganjoorClient{baseURL: server.URL, http: server.Client(), concurrency: 2, retryBase: time.Millisecond}
	if _, err := c.FetchAll(context.Background()); err == nil {
		t.Fatal("partial ganjoor sync reported success")
	}
	c.baseURL = "https://api.ganjoor.net.evil.com"
	if _, err := c.FetchAll(context.Background()); err == nil {
		t.Fatal("unknown host accepted")
	}
}

func TestWave1RecordMeasurement(t *testing.T) {
	verses := make([]string, 20)
	for i := range verses {
		verses[i] = strings.Repeat("verse ", 20)
	}
	f := Fortune{ID: "ganjoor-1", PoemID: 1, Order: 1, Title: "t", Verses: verses, Source: "ganjoor", SourceURL: "https://ganjoor.net/hafez/ghazal/sh1", License: "public domain", ContentHash: strings.Repeat("a", 64)}
	after, _ := bson.Marshal(f)
	before, _ := bson.Marshal(map[string]any{"_id": f.ID, "poem_id": 1, "order": 1, "title": "t", "verses": verses, "source": "ganjoor", "source_url": f.SourceURL, "license": f.License, "content_hash": f.ContentHash, "interpretation": strings.Repeat("interp ", 200)})
	t.Logf("fortune record with interpretation before=%d bytes without after=%d bytes saving=%d", len(before), len(after), len(before)-len(after))
	if len(after) >= len(before) {
		t.Fatal("record not smaller without interpretation")
	}
}
