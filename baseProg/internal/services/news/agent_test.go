package news

import (
	"context"
	"strings"
	"testing"
	"time"
)

type staticFetcher map[string]Article

func (staticFetcher) Name() string                                           { return "fixture" }
func (f staticFetcher) FetchAll(context.Context) (map[string]Article, error) { return f, nil }

func TestAgentEventExcludesFullContent(t *testing.T) {
	store := newTestStore(t)
	large := strings.Repeat("x", 1<<20)
	var subject string
	var payload []byte
	agent := &fetchAgent{client: staticFetcher{"large": {ID: "large", Title: "Large", ContentText: large, ContentHTML: "<p>" + large + "</p>", ExtractionStatus: ExtractionExtracted}}, store: store, timeout: time.Second, publish: func(s string, b []byte) error { subject, payload = s, append([]byte(nil), b...); return nil }}
	if err := agent.Run(context.Background()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if subject != "events.news.updated" {
		t.Fatalf("subject = %q", subject)
	}
	if len(payload) > 10_000 || strings.Contains(string(payload), large[:100]) || strings.Contains(string(payload), "content_text") || strings.Contains(string(payload), "content_html") {
		t.Fatalf("event leaked full content; payload bytes=%d", len(payload))
	}
}
