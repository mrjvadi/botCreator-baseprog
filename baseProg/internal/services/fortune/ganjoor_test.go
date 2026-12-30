package fortune

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fixtureServer serves fixed, hand-written fixtures shaped like real
// Ganjoor API responses (verified empirically against api.ganjoor.net
// before writing this package — see plans/010's verification note) —
// never a live network call in unit tests.
func fixtureServer(t *testing.T, catPoems []ganjoorCatPoem, poems map[int]ganjoorPoemResponse) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("/api/ganjoor/cat/%d", ganjoorGhazalCatID), func(w http.ResponseWriter, r *http.Request) {
		resp := ganjoorCatResponse{}
		resp.Cat.Poems = catPoems
		json.NewEncoder(w).Encode(resp)
	})
	for id, poem := range poems {
		id, poem := id, poem
		mux.HandleFunc(fmt.Sprintf("/api/ganjoor/poem/%d", id), func(w http.ResponseWriter, r *http.Request) {
			json.NewEncoder(w).Encode(poem)
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchAllOrdersAndNormalizesVerses(t *testing.T) {
	catPoems := []ganjoorCatPoem{
		{ID: 2130, Title: "غزل شمارهٔ ۱"},
		{ID: 2131, Title: "غزل شمارهٔ ۲"},
	}
	poems := map[int]ganjoorPoemResponse{
		2130: {
			ID: 2130, Title: "غزل شمارهٔ ۱", FullURL: "/hafez/ghazal/sh1",
			// Deliberately out of vOrder to verify normalizePoem re-sorts.
			Verses: []ganjoorVerse{
				{VOrder: 2, Text: "که عشق آسان نمود اول ولی افتاد مشکل‌ها"},
				{VOrder: 1, Text: "الا یا ایها الساقی ادر کأسا و ناولها"},
				{VOrder: 3, Text: "  "}, // blank after trim — must be dropped
			},
		},
		2131: {
			ID: 2131, Title: "غزل شمارهٔ ۲", FullURL: "/hafez/ghazal/sh2",
			Verses: []ganjoorVerse{
				{VOrder: 1, Text: "صلاح کار کجا و من خراب کجا"},
				{VOrder: 2, Text: "ببین تفاوت ره از کجاست تا به کجا"},
			},
		},
	}
	srv := fixtureServer(t, catPoems, poems)
	client := &ganjoorClient{baseURL: srv.URL, http: srv.Client(), concurrency: 4}

	got, err := client.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 fortunes, got %d", len(got))
	}

	f1, ok := got["ganjoor-2130"]
	if !ok {
		t.Fatalf("missing ganjoor-2130")
	}
	if f1.Order != 1 {
		t.Fatalf("expected poem 2130 to keep TOC order 1, got %d", f1.Order)
	}
	if len(f1.Verses) != 2 {
		t.Fatalf("expected blank verse to be dropped, got %d verses: %v", len(f1.Verses), f1.Verses)
	}
	if f1.Verses[0] != "الا یا ایها الساقی ادر کأسا و ناولها" {
		t.Fatalf("expected verses re-sorted by vOrder, got %v", f1.Verses)
	}
	if f1.Source != "ganjoor" || f1.SourceURL != "https://ganjoor.net/hafez/ghazal/sh1" {
		t.Fatalf("unexpected provenance: source=%q url=%q", f1.Source, f1.SourceURL)
	}
	if f1.License == "" {
		t.Fatalf("expected a non-empty license/provenance string")
	}
	if f1.Interpretation != nil {
		t.Fatalf("expected no interpretation to be synthesized from Ganjoor data, got %+v", f1.Interpretation)
	}
	if f1.ContentHash == "" {
		t.Fatalf("expected a content hash to be set")
	}

	f2 := got["ganjoor-2131"]
	if f2.Order != 2 {
		t.Fatalf("expected poem 2131 to keep TOC order 2, got %d", f2.Order)
	}
}

func TestFetchAllPartialFailureStillReturnsSuccessfulPoems(t *testing.T) {
	catPoems := []ganjoorCatPoem{
		{ID: 2130, Title: "غزل شمارهٔ ۱"},
		{ID: 9999, Title: "missing poem"}, // no fixture registered -> 404
	}
	poems := map[int]ganjoorPoemResponse{
		2130: {ID: 2130, Title: "غزل شمارهٔ ۱", FullURL: "/hafez/ghazal/sh1", Verses: []ganjoorVerse{{VOrder: 1, Text: "بیت اول"}}},
	}
	srv := fixtureServer(t, catPoems, poems)
	client := &ganjoorClient{baseURL: srv.URL, http: srv.Client(), concurrency: 4}

	got, err := client.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 successful fortune despite one failure, got %d", len(got))
	}
}

func TestFetchAllEmptyCatalogErrors(t *testing.T) {
	srv := fixtureServer(t, nil, nil)
	client := &ganjoorClient{baseURL: srv.URL, http: srv.Client(), concurrency: 4}
	if _, err := client.FetchAll(context.Background()); err == nil {
		t.Fatalf("expected an error for an empty ghazal catalog")
	}
}

func TestFetchAllAllPoemsFailErrors(t *testing.T) {
	catPoems := []ganjoorCatPoem{{ID: 1, Title: "x"}}
	srv := fixtureServer(t, catPoems, nil) // no poem fixture registered
	client := &ganjoorClient{baseURL: srv.URL, http: srv.Client(), concurrency: 4}
	if _, err := client.FetchAll(context.Background()); err == nil {
		t.Fatalf("expected an error when every poem fetch fails")
	}
}

func TestGanjoorClientHonorsContextTimeout(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc(fmt.Sprintf("/api/ganjoor/cat/%d", ganjoorGhazalCatID), func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		json.NewEncoder(w).Encode(ganjoorCatResponse{})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	client := &ganjoorClient{baseURL: srv.URL, http: srv.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	if _, err := client.listGhazals(ctx); err == nil {
		t.Fatalf("expected a timeout error")
	}
}
