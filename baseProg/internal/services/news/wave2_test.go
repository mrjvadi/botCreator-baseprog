package news

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestWave2RobotsErrorNegativeCache(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	client := fixtureSafeClient(t, srv, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	ex := newExtractor(client, "test-agent", 0)
	u := "http://public.test/article"
	for i := 0; i < 3; i++ {
		if ex.allowedByRobotsURL(context.Background(), u) {
			t.Fatal("robots 500 must deny")
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("robots fetched %d times, want 1 (negative cache)", hits.Load())
	}
}

func TestWave2DegradedWithoutMongo(t *testing.T) {
	svc := New(Config{})
	if svc.Agents() != nil {
		t.Fatal("degraded news must have no agents")
	}
	for _, ep := range svc.Endpoints() {
		if _, err := ep.Handler(context.Background(), []byte(`{}`)); err == nil || !strings.Contains(err.Error(), "unavailable") {
			t.Fatalf("endpoint %s degraded error = %v", ep.Name, err)
		}
	}
}

// Checkpoint 96 probes: licensed dedupe winner, robots failed cap,
// no silent Hacker News fallback.
func TestRound2DedupeLicensedWinner(t *testing.T) {
	url := "https://publisher.example/story"
	fetcher := &catalogFetcher{providers: []DiscoveryProvider{
		staticProvider{name: "aaa", candidates: []Candidate{{
			Title: "Story", URL: url, Feed: "aaa-discovery", LicenseMode: LicenseDiscovery}}},
		staticProvider{name: "zzz", candidates: []Candidate{{
			Title: "Story", URL: url, Feed: "zzz-licensed", LicenseMode: LicenseLicensedAccountTerms,
			AllowFullText: true, ContentText: "licensed full body"}}},
	}}
	out, err := fetcher.FetchAll(context.Background())
	if err != nil || len(out) != 1 {
		t.Fatalf("fetch: %v %d articles", err, len(out))
	}
	for _, a := range out {
		if a.LicenseMode != LicenseLicensedAccountTerms || a.ContentText != "licensed full body" {
			t.Fatalf("licensed content lost to alphabetical discovery feed: %+v", a)
		}
	}
}

func TestRound2RobotsFailedCacheCap(t *testing.T) {
	ex := &Extractor{robots: make(map[string]robotsCacheEntry)}
	for i := 0; i < 400; i++ {
		ex.cacheRobotsEntry("https://origin"+itoa(i)+".example",
			robotsCacheEntry{failed: true})
	}
	if len(ex.robots) > 256 {
		t.Fatalf("failed robots cache grew to %d, cap 256", len(ex.robots))
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	return string(b)
}

func TestRound2NoSilentHackerNewsFallback(t *testing.T) {
	fetcher, _ := buildFetcher(Config{}, nil)
	if fetcher != nil {
		t.Fatalf("empty provider config must degrade, got %T", fetcher)
	}
}

// Checkpoint 96 probe: the media lock is not held across download.
func TestRound2MediaLockNotHeldDuringDownload(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html>not an image</html>"))
	}))
	defer srv.Close()
	client := fixtureSafeClient(t, srv, mapResolver{"image.test": net.ParseIP("93.184.216.34")})
	store := &mediaStore{http: client}
	done := make(chan error, 1)
	go func() {
		_, err := store.Save(context.Background(), "http://image.test/slow")
		done <- err
	}()
	<-entered
	if !mediaMu.TryLock() {
		close(release)
		t.Fatal("media lock held across download")
	}
	mediaMu.Unlock()
	close(release)
	if err := <-done; err == nil {
		t.Fatal("non-image must be rejected")
	}
}
