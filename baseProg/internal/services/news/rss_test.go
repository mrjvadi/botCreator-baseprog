package news

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRSSProviderParsesRSSAndMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>Fixture News</title><item><guid>one</guid><title>World fixture</title><link>https://publisher.example/story</link><description><![CDATA[<p>Synthetic summary</p>]]></description><pubDate>Wed, 05 Aug 2026 12:00:00 GMT</pubDate></item></channel></rss>`))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"feed.test": net.ParseIP("93.184.216.34")})
	provider := &rssProvider{feed: FeedConfig{ID: "fixture", URL: "http://feed.test/rss", Country: "US", Language: "en", LicenseMode: "discovery"}, http: client, limit: 10}
	got, err := provider.Discover(context.Background())
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got) != 1 || got[0].Title != "World fixture" || got[0].Publisher != "Fixture News" || got[0].Summary != "Synthetic summary" {
		t.Fatalf("unexpected candidates: %+v", got)
	}
}

func TestRSSProviderParsesRDFTopLevelItems(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`<?xml version="1.0"?><rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><channel><title>RDF Fixture</title></channel><item><title>Top level item</title><link>https://publisher.example/rdf</link><description>Summary</description></item></rdf:RDF>`))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"feed.test": net.ParseIP("93.184.216.34")})
	got, err := (&rssProvider{feed: FeedConfig{ID: "rdf", URL: "http://feed.test/rss"}, http: client}).Discover(context.Background())
	if err != nil || len(got) != 1 || got[0].Title != "Top level item" {
		t.Fatalf("RDF result=%+v err=%v", got, err)
	}
}
