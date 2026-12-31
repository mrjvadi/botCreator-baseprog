package news

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchAll(t *testing.T) {
	items := map[string]string{
		"1": `{"id":1,"title":"A real story","url":"https://example.com/a","time":1700000000,"type":"story"}`,
		"2": `{"id":2,"title":"","time":1700000001,"type":"story"}`,      // no title — skipped
		"3": `{"id":3,"title":"Dead one","time":1700000002,"dead":true}`, // dead — skipped
		"4": `{"id":4,"title":"Ask HN: something","time":1700000003}`,    // no url — falls back to HN link
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/topstories.json":
			w.Write([]byte(`[1,2,3,4]`))
		default:
			// /item/{id}.json
			id := r.URL.Path[len("/item/") : len(r.URL.Path)-len(".json")]
			body, ok := items[id]
			if !ok {
				w.Write([]byte(`null`))
				return
			}
			w.Write([]byte(body))
		}
	}))
	defer srv.Close()

	c := &hnClient{baseURL: "http://hn.test", http: fixtureSafeClient(t, srv, mapResolver{"hn.test": net.ParseIP("93.184.216.34")}), limit: 10}
	got, err := c.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}

	a, ok := got["1"]
	if !ok {
		t.Fatal("expected article 1 in result")
	}
	if a.Title != "A real story" || a.URL != "https://example.com/a" || a.Source != "hackernews" {
		t.Errorf("unexpected article: %+v", a)
	}

	if _, ok := got["2"]; ok {
		t.Error("expected article 2 (empty title) to be skipped")
	}
	if _, ok := got["3"]; ok {
		t.Error("expected article 3 (dead) to be skipped")
	}

	ask, ok := got["4"]
	if !ok {
		t.Fatal("expected article 4 (Ask HN, no url) to be present")
	}
	if ask.URL != "https://news.ycombinator.com/item?id=4" {
		t.Errorf("expected fallback HN link, got %q", ask.URL)
	}

	if len(got) != 2 {
		t.Errorf("expected exactly 2 usable articles, got %d: %v", len(got), got)
	}
}

func TestFetchAllRespectsLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/topstories.json" {
			w.Write([]byte(`[1,2,3,4,5]`))
			return
		}
		id := r.URL.Path[len("/item/") : len(r.URL.Path)-len(".json")]
		w.Write([]byte(`{"id":` + id + `,"title":"story ` + id + `","time":1700000000}`))
	}))
	defer srv.Close()

	c := &hnClient{baseURL: "http://hn.test", http: fixtureSafeClient(t, srv, mapResolver{"hn.test": net.ParseIP("93.184.216.34")}), limit: 2}
	got, err := c.fetchAll(context.Background())
	if err != nil {
		t.Fatalf("fetchAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected exactly 2 articles (limit truncates the 5 top IDs to 2), got %d: %v", len(got), got)
	}
	if _, ok := got["1"]; !ok {
		t.Error("expected article 1 (within the limit) to be present")
	}
	if _, ok := got["5"]; ok {
		t.Error("expected article 5 (beyond the limit) to be absent")
	}
}
