package news

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fullTextPage is a synthetic publisher page every license mode is
// offered; only a recorded publisher-policy grant may extract it.
func licenseFixture(t *testing.T) (*catalogFetcher, *int) {
	t.Helper()
	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.URL.Path == "/robots.txt" {
			w.Write([]byte("User-agent: *\nAllow: /\n"))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><head><meta property="og:image" content="http://public.test/img.jpg"></head><body><article><p>Synthetic full body with more than twenty ordinary words so extraction would succeed if the license allowed it to run at all here today.</p></article></body></html>`))
	}))
	t.Cleanup(server.Close)
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	return &catalogFetcher{extractor: newExtractor(client, "BaseProgNewsBot", 0), concurrency: 1}, &hits
}

func TestLicenseMatrixAllModes(t *testing.T) {
	fetcher, hits := licenseFixture(t)
	base := Candidate{
		Title: "Headline", URL: "http://public.test/story", Publisher: "Publisher",
		Feed: "feed-1", Summary: strings.Repeat("summary ", 100),
		ContentText: "provider supplied full body", ImageURL: "http://public.test/img.jpg",
		PublishedAt: time.Now(),
	}
	cases := []struct {
		name        string
		mode        string
		grantText   bool
		grantImage  bool
		wantContent bool
		wantScrape  bool
	}{
		{"discovery", LicenseDiscovery, false, false, false, false},
		{"discovery with grant still metadata", LicenseDiscovery, true, true, false, false},
		{"metadata", LicenseMetadata, false, false, false, false},
		{"unknown fail-closed", "something-else", true, true, false, false},
		{"empty fail-closed", "", true, true, false, false},
		{"publisher_policy no grant", LicensePublisherPolicy, false, false, false, false},
		{"publisher_policy grant", LicensePublisherPolicy, true, false, true, true},
		{"licensed no grant", LicenseLicensedAccountTerms, false, false, false, false},
		{"licensed grant uses provider body, never scrapes", LicenseLicensedAccountTerms, true, true, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			*hits = 0
			c := base
			c.LicenseMode, c.AllowFullText, c.AllowImage = tc.mode, tc.grantText, tc.grantImage
			a, ok := fetcher.processCandidate(context.Background(), c)
			if !ok {
				t.Fatal("candidate dropped")
			}
			if tc.wantContent && a.ContentText == "" {
				t.Fatalf("expected full text, got %+v", a)
			}
			if !tc.wantContent && (a.ContentText != "" || a.ContentHTML != "" || a.Image.OriginalURL != "" || a.Image.ID != "") {
				t.Fatalf("license leak: content=%q html=%q image=%+v", a.ContentText, a.ContentHTML, a.Image)
			}
			if tc.wantScrape && *hits == 0 {
				t.Fatal("publisher_policy grant did not extract")
			}
			if !tc.wantScrape && *hits != 0 {
				t.Fatalf("publisher page was fetched %d times without extraction right", *hits)
			}
			if a.LicenseMode == "" || a.Attribution != "Publisher" || a.URL == "" {
				t.Fatalf("license/attribution/link missing: %+v", a)
			}
			if len([]rune(a.Summary)) > maxSummaryRunes {
				t.Fatalf("summary over cap: %d runes", len([]rune(a.Summary)))
			}
			// Summary/event view carries license + attribution, no body.
			view := a.SummaryView()
			data, _ := json.Marshal(view)
			if view.LicenseMode != a.LicenseMode || view.Attribution != "Publisher" || strings.Contains(string(data), "full body") {
				t.Fatalf("summary view leak/missing license: %s", data)
			}
			if !tc.grantImage && view.Image.OriginalURL != "" {
				t.Fatalf("summary image leak: %+v", view.Image)
			}
		})
	}
}

func TestEnforceLicenseStripsLegacyDocument(t *testing.T) {
	legacy := Article{
		Title: "<script>alert(1)</script>Headline", URL: "javascript:alert(1)",
		Publisher: "Pub", ContentText: "old full text", ContentHTML: "<p>old</p>",
		ExtractionStatus: ExtractionExtracted,
		Image:            MediaRef{ID: "x", OriginalURL: "https://img.example/x.jpg"},
	}
	got := enforceLicense(legacy)
	if got.ContentText != "" || got.ContentHTML != "" || got.Image.ID != "" || got.URL != "" {
		t.Fatalf("legacy leak: %+v", got)
	}
	if strings.Contains(got.Title, "<") || got.LicenseMode != LicenseMetadata {
		t.Fatalf("title/mode not sanitized: %+v", got)
	}
}

func TestCandidateTitleAndURLSanitized(t *testing.T) {
	fetcher := &catalogFetcher{concurrency: 1}
	for _, raw := range []string{"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "//evil.example/x", "https://user:pass@publisher.example/x"} {
		if _, ok := fetcher.processCandidate(context.Background(), Candidate{Title: "T", URL: raw, LicenseMode: LicenseDiscovery}); ok {
			t.Fatalf("unsafe URL stored: %s", raw)
		}
	}
	a, ok := fetcher.processCandidate(context.Background(), Candidate{
		Title: "<img src=x onerror=alert(1)>Real headline", URL: "https://publisher.example/a?utm_source=x",
		Publisher: "<b>Pub</b>", LicenseMode: LicenseDiscovery,
	})
	if !ok || strings.Contains(a.Title, "<") || strings.Contains(a.Publisher, "<") || strings.Contains(a.URL, "utm_") {
		t.Fatalf("unsanitized candidate: %+v ok=%v", a, ok)
	}
}

func TestCanonicalForeignHostIgnoredAndRobotsWildcard(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Write([]byte("User-agent: *\nDisallow: /private/*$\nDisallow: /*?secret=\n"))
		default:
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte(`<html><head><link rel="canonical" href="https://victim.example/stolen"></head><body><article><p>Synthetic body with more than twenty ordinary words so extraction would succeed if the license allowed it to run at all here.</p></article></body></html>`))
		}
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	extractor := newExtractor(client, "BaseProgNewsBot", 0)
	got := extractor.Extract(context.Background(), Article{
		URL: "http://public.test/story", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true,
	})
	if got.CanonicalURL != "http://public.test/story" {
		t.Fatalf("foreign canonical accepted: %q", got.CanonicalURL)
	}
	rules := parseRobots("User-agent: *\nDisallow: /private/*$\nDisallow: /*?secret=\n")
	if rules.Allowed("/private/x", "bot") || rules.Allowed("/a?secret=1", "bot") || !rules.Allowed("/public", "bot") {
		t.Fatal("robots wildcard/$/query matching wrong")
	}
	blocked := extractor.Extract(context.Background(), Article{
		URL: "http://public.test/private/x", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true,
	})
	if blocked.ExtractionStatus != ExtractionRobotsDenied || blocked.ContentText != "" {
		t.Fatalf("robots wildcard not enforced: %+v", blocked)
	}
}

func TestFeedCatalogValidation(t *testing.T) {
	good := []FeedConfig{{ID: "a", Provider: "rss", URL: "https://feed.example/rss", LicenseMode: LicensePublisherPolicy, Enabled: true}}
	if err := validateFeedCatalog(good); err != nil {
		t.Fatalf("good catalog rejected: %v", err)
	}
	bad := [][]FeedConfig{
		{{ID: "a", Provider: "rss", URL: "https://feed.example/rss", LicenseMode: "unknown", Enabled: true}},
		{{ID: "a", Provider: "rss", URL: "http://feed.example/rss", LicenseMode: LicenseDiscovery, Enabled: true}},
		{{ID: "a", Provider: "rss", URL: "https://feed.example/rss", LicenseMode: LicenseDiscovery, AllowFullText: true, Enabled: true}},
		{{ID: "a", Provider: "nope", URL: "https://feed.example/rss", LicenseMode: LicenseDiscovery, Enabled: true}},
		{{ID: "a", Provider: "rss", URL: "https://feed.example/rss", LicenseMode: LicenseDiscovery, Enabled: true},
			{ID: "a", Provider: "rss", URL: "https://feed.example/2", LicenseMode: LicenseDiscovery, Enabled: true}},
	}
	for i, feeds := range bad {
		if err := validateFeedCatalog(feeds); err == nil {
			t.Fatalf("bad catalog %d accepted", i)
		}
	}
}

func TestMeaningfulEqualIgnoresBookkeeping(t *testing.T) {
	a := Article{ID: "1", Title: "T", DiscoveredAt: time.Unix(100, 0), FetchedAt: time.Unix(100, 0)}
	b := a
	b.DiscoveredAt, b.FetchedAt = time.Unix(200, 0), time.Unix(200, 0)
	if !meaningfulEqual(a, b) {
		t.Fatal("timestamp-only change counted as meaningful (replace every cycle)")
	}
	b.Title = "T2"
	if meaningfulEqual(a, b) {
		t.Fatal("title change not meaningful")
	}
}
