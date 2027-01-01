package news

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Record optimization measurement (D2-P2-17): the legacy record
// stored content_text AND content_html; the current record stores
// one text copy and no content_html key in BSON at all.
func TestArticleRecordSizeOptimized(t *testing.T) {
	body := strings.Repeat("word ", 2000) // 10000 bytes
	a := Article{
		ID: "1", Title: "Title", URL: "https://example.com/a",
		Publisher: "Publisher", LicenseMode: LicensePublisherPolicy,
		FullTextAllowed: true, ContentText: body,
		Summary: strings.Repeat("s", 320), ExtractionStatus: ExtractionExtracted,
		PublishedAt: "2026-08-05 10:00:00",
	}
	current, err := bson.Marshal(enforceLicense(a))
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := bson.Marshal(bson.M{
		"_id": "1", "title": "Title", "url": "https://example.com/a",
		"publisher": "Publisher", "license_mode": LicensePublisherPolicy,
		"full_text_allowed": true, "content_text": body,
		"content_html": "<p>" + body + "</p>",
		"summary":      strings.Repeat("s", 320), "extraction_status": ExtractionExtracted,
		"published_at": "2026-08-05 10:00:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("record bytes: legacy dual-text=%d current single-text=%d saved=%d", len(legacy), len(current), len(legacy)-len(current))
	if len(current) >= len(legacy) {
		t.Fatalf("current record %d not smaller than legacy %d", len(current), len(legacy))
	}
	if strings.Contains(string(current), "content_html") {
		t.Fatal("content_html must not be stored")
	}
	// Metadata-only record (the default for every current feed).
	meta := enforceLicense(Article{ID: "2", Title: "T", URL: "https://example.com/b", LicenseMode: LicenseDiscovery, Summary: strings.Repeat("s", 900), ContentText: body})
	metaRaw, _ := bson.Marshal(meta)
	t.Logf("metadata-only record bytes=%d summary_runes=%d", len(metaRaw), len([]rune(meta.Summary)))
	if meta.ContentText != "" || len([]rune(meta.Summary)) > 320 {
		t.Fatalf("metadata record leaked content or long summary: %+v", meta)
	}
}

func TestCachedSummaryReEnforcedOnRead(t *testing.T) {
	planted := []byte(`{"count":9,"articles":[{"id":"1","title":"<script>x</script>Head","url":"javascript:alert(1)","license_mode":"unknown","summary":"` +
		strings.Repeat("a", 900) + `","extraction_status":"extracted","image":{"id":"i1","original_url":"https://example.com/i.jpg"}}]}`)
	out, ok := sanitizeCachedSummaries(planted)
	if !ok {
		t.Fatal("valid cache payload rejected")
	}
	var payload struct {
		Count    int              `json:"count"`
		Articles []ArticleSummary `json:"articles"`
	}
	if err := json.Unmarshal(out, &payload); err != nil {
		t.Fatal(err)
	}
	a := payload.Articles[0]
	if payload.Count != 1 || a.LicenseMode != LicenseMetadata || a.URL != "" || a.Image.ID != "" ||
		len([]rune(a.Summary)) > 320 || strings.Contains(a.Title, "<") || a.ExtractionStatus != ExtractionMetadataOnly {
		t.Fatalf("cache read not enforced: %+v", a)
	}
	if _, ok := sanitizeCachedSummaries([]byte(`not json`)); ok {
		t.Fatal("malformed cache must be a miss")
	}
}

func TestUnknownDateAndLanguageNormalization(t *testing.T) {
	if formatPublishedAt(time.Time{}) != "" {
		t.Fatal("unknown date must stay empty, not now")
	}
	if normalizeLanguage("Persian") != "fa" || normalizeLanguage("en-US") != "en" || normalizeLanguage("English") != "en" {
		t.Fatal("language normalization failed")
	}
	if normalizeCountry("Iran") != "IR" || normalizeCountry("us") != "US" || normalizeCountry("United States") != "US" {
		t.Fatal("country normalization failed")
	}
	if got := summarize(strings.Repeat("a", 900), 320); len([]rune(got)) > 320 {
		t.Fatalf("summary %d runes over cap", len([]rune(got)))
	}
}

type wave1Provider struct {
	name string
	out  []Candidate
	err  error
}

func (p wave1Provider) Name() string { return p.name }
func (p wave1Provider) Discover(context.Context) ([]Candidate, error) {
	return p.out, p.err
}

func TestPartialProviderFailureStillReturnsRest(t *testing.T) {
	f := &catalogFetcher{providers: []DiscoveryProvider{
		wave1Provider{name: "dead", err: errors.New("boom")},
		wave1Provider{name: "alive", out: []Candidate{{Title: "Head", URL: "https://example.com/a", LicenseMode: LicenseDiscovery}}},
	}}
	articles, err := f.FetchAll(context.Background())
	if err != nil || len(articles) != 1 {
		t.Fatalf("articles=%v err=%v", articles, err)
	}
}

func TestFlexIntStrict(t *testing.T) {
	for _, bad := range []string{`""1""`, `" 1"`, `1.5`, `"1x"`} {
		var n flexInt
		if err := json.Unmarshal([]byte(bad), &n); err == nil {
			t.Fatalf("flexInt accepted %s", bad)
		}
	}
	var n flexInt
	if err := json.Unmarshal([]byte(`"42"`), &n); err != nil || n != 42 {
		t.Fatalf("flexInt quoted number: %v %d", err, n)
	}
}

func TestArticleRetentionDefaultBounded(t *testing.T) {
	if newArticleRetention(nil, 0).days != 90 || newArticleRetention(nil, -5).days != 90 {
		t.Fatal("article retention must default to a bounded 90 days")
	}
}
