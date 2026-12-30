package news

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

type staticProvider struct {
	name       string
	candidates []Candidate
	err        error
}

func (p staticProvider) Name() string                                  { return p.name }
func (p staticProvider) Discover(context.Context) ([]Candidate, error) { return p.candidates, p.err }

func TestCatalogFetcherDeduplicatesNormalizedURLs(t *testing.T) {
	fetcher := &catalogFetcher{concurrency: 2, providers: []DiscoveryProvider{
		staticProvider{name: "one", candidates: []Candidate{{Title: "One", URL: "https://example.com/story?utm_source=feed", Feed: "one"}}},
		staticProvider{name: "two", candidates: []Candidate{{Title: "Two", URL: "https://example.com/story", Feed: "two"}}},
	}}
	got, err := fetcher.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected one deduplicated article, got %+v", got)
	}
}

func TestCatalogFetcherFailsWhenEveryProviderFails(t *testing.T) {
	fetcher := &catalogFetcher{providers: []DiscoveryProvider{staticProvider{name: "bad", err: errors.New("offline")}}}
	if _, err := fetcher.FetchAll(context.Background()); err == nil {
		t.Fatal("expected discovery error")
	}
}

func TestGDELTProviderParsesMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"articles":[{"url":"https://publisher.example/a","title":"Fixture headline","domain":"publisher.example","language":"English","sourcecountry":"United States","seendate":"20260805T120000Z"}]}`))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"gdelt.test": net.ParseIP("93.184.216.34")})
	provider := &gdeltProvider{feed: FeedConfig{ID: "gdelt-fixture", URL: "http://gdelt.test/api", LicenseMode: "metadata"}, http: client, limit: 10}
	got, err := provider.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got) != 1 || got[0].Publisher != "publisher.example" || got[0].Language != "English" {
		t.Fatalf("unexpected result: %+v", got)
	}
}
