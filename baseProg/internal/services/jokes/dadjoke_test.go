package jokes

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDadJokeProviderPaginatesUntilTotalPages(t *testing.T) {
	// Shape mirrors icanhazdadjoke.com/search, verified empirically —
	// no live network call in the test.
	pagesServed := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Errorf("accept=%q", got)
		}
		pagesServed++
		page := r.URL.Query().Get("page")
		switch page {
		case "1":
			fmt.Fprint(w, `{"current_page":1,"total_pages":2,"results":[{"id":"a1","joke":"Fixture dad joke one."},{"id":"a2","joke":"Fixture dad joke two."}]}`)
		case "2":
			fmt.Fprint(w, `{"current_page":2,"total_pages":2,"results":[{"id":"a3","joke":"Fixture dad joke three."}]}`)
		default:
			t.Fatalf("unexpected page %q", page)
		}
	}))
	defer server.Close()

	p := &dadJokeProvider{baseURL: server.URL, http: server.Client(), userAgent: "test-agent"}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if pagesServed != 2 {
		t.Fatalf("expected exactly 2 pages served (stop at total_pages), got %d", pagesServed)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 jokes, got %d: %+v", len(got), got)
	}
	for _, j := range got {
		if !j.Safe || j.Language != "en" || j.Category != "dad-joke" || j.Source != "icanhazdadjoke" || j.License == "" {
			t.Fatalf("unexpected joke: %+v", j)
		}
	}
}

func TestDadJokeProviderRespectsPageLimit(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		fmt.Fprintf(w, `{"current_page":%s,"total_pages":50,"results":[{"id":"x","joke":"Fixture joke."}]}`, r.URL.Query().Get("page"))
	}))
	defer server.Close()

	p := &dadJokeProvider{baseURL: server.URL, http: server.Client(), pages: 2}
	if _, err := p.FetchAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("expected pages capped at 2, got %d calls", calls)
	}
}

func TestDadJokeProviderDedupesIdenticalTextAcrossPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"current_page":1,"total_pages":1,"results":[{"id":"dup1","joke":"Same fixture joke text."},{"id":"dup2","joke":"Same fixture joke text."}]}`)
	}))
	defer server.Close()

	p := &dadJokeProvider{baseURL: server.URL, http: server.Client()}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected identical joke text to dedupe to 1 entry, got %d: %+v", len(got), got)
	}
}

func TestDadJokeProviderRejectsBadStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	p := &dadJokeProvider{baseURL: server.URL, http: server.Client()}
	if _, err := p.FetchAll(context.Background()); err == nil {
		t.Fatal("expected error for 500 status")
	}
}
