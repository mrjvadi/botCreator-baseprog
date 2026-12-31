package news

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestExtractorRespectsRobotsAndSanitizesHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt":
			w.Write([]byte("User-agent: *\nDisallow: /blocked\nAllow: /article\n"))
		case "/article":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write([]byte(`<html><head><link rel="canonical" href="/canonical"><meta property="og:image" content="/image.jpg"></head><body><nav>menu</nav><article><h1>Fixture title</h1><p>This synthetic article contains enough words to exercise extraction without copying any real publisher material or copyrighted news content.</p><script>alert(1)</script><p><a href="javascript:alert(1)" onclick="bad()">unsafe link</a> and <strong>safe text</strong> for the local archive.</p></article></body></html>`))
		default:
			w.Header().Set("Content-Type", "text/html")
			w.Write([]byte("<html><body>blocked fixture content with enough words that would otherwise be extracted by the article parser for this unit test only.</body></html>"))
		}
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	extractor := newExtractor(client, "BaseProgNewsBot", 0)
	got := extractor.Extract(context.Background(), Article{Title: "Fixture", URL: "http://public.test/article", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true, ImageAllowed: true})
	if got.ExtractionStatus != ExtractionExtracted {
		t.Fatalf("status = %q, error=%q", got.ExtractionStatus, got.ExtractionError)
	}
	if got.CanonicalURL != "http://public.test/canonical" {
		t.Fatalf("canonical = %q", got.CanonicalURL)
	}
	if got.Image.OriginalURL != "http://public.test/image.jpg" {
		t.Fatalf("image = %q", got.Image.OriginalURL)
	}
	if got.ContentHTML != "" {
		t.Fatalf("ContentHTML must not be stored (derived on read): %s", got.ContentHTML)
	}
	if strings.Contains(got.ContentText, "alert(1)") {
		t.Fatalf("script text remained: %s", got.ContentText)
	}
	blocked := extractor.Extract(context.Background(), Article{Title: "Blocked", URL: "http://public.test/blocked", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true})
	if blocked.ExtractionStatus != ExtractionRobotsDenied {
		t.Fatalf("blocked status = %q", blocked.ExtractionStatus)
	}
}

func TestExtractorDetectsPaywall(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			w.Write([]byte("User-agent: *\nAllow: /\n"))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><body><article><p>Subscribe to continue reading this article and access the remaining synthetic fixture content for this test.</p></article></body></html>"))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	got := newExtractor(client, "BaseProgNewsBot", 0).Extract(context.Background(), Article{URL: "http://public.test/paywall", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true})
	if got.ExtractionStatus != ExtractionPaywalled {
		t.Fatalf("status = %q", got.ExtractionStatus)
	}
}

func TestExtractorAllowsMissingRobotsFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><body><article><p>This synthetic fixture has enough ordinary words to confirm that a missing robots file follows the standard allow behavior without weakening ambiguous network failure handling.</p><p>Additional safe text completes extraction.</p></article></body></html>"))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	got := newExtractor(client, "BaseProgNewsBot", 0).Extract(context.Background(), Article{URL: "http://public.test/article", LicenseMode: LicensePublisherPolicy, FullTextAllowed: true})
	if got.ExtractionStatus != ExtractionExtracted {
		t.Fatalf("status=%q error=%q", got.ExtractionStatus, got.ExtractionError)
	}
}
