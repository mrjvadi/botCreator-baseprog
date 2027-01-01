package links

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

func testService(t *testing.T) *Service {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	cfg := platformconfig.LinksConfig{
		PublicBaseURL: "https://go.example.com", DailyUnitCap: 1000,
		MaxLinksPerOwner: 100, StatsRetentionDays: 90, AbuseReportThreshold: 2,
	}
	cfg.Enabled = true
	var db *mongo.Database
	if url := os.Getenv("MONGO_TEST_URL"); url != "" {
		client, err := mongo.Connect(options.Client().ApplyURI(url))
		if err == nil {
			db = client.Database("links_test")
			t.Cleanup(func() { _ = db.Drop(context.Background()) })
		}
	}
	return New(Config{
		LinksConfig: cfg,
		Redis:       redis.NewClient(&redis.Options{Addr: mr.Addr()}),
		Mongo:       db,
	})
}

func ctxFor(owner, key string) context.Context {
	return core.WithCaller(context.Background(), core.Caller{Owner: owner, KeyID: key})
}

func TestValidateTarget(t *testing.T) {
	good := []string{"https://example.com/page", "https://sub.example.co.ir/a?b=1"}
	for _, u := range good {
		if _, err := ValidateTarget(u); err != nil {
			t.Fatalf("good target %s rejected: %v", u, err)
		}
	}
	bad := []string{
		"http://example.com", "https://127.0.0.1/x", "https://user:pass@example.com",
		"https://bit.ly/abc", "https://localhost/x", "https://example.local/x",
		"javascript:alert(1)", "https://example.com:8443/x", "",
	}
	for _, u := range bad {
		if _, err := ValidateTarget(u); err == nil {
			t.Fatalf("bad target %s accepted", u)
		}
	}
}

func TestQREncoderStructure(t *testing.T) {
	modules, version, err := EncodeQR("https://go.example.com/r/AbC1234")
	if err != nil {
		t.Fatal(err)
	}
	if version < 1 || version > 6 || len(modules) != 17+4*version {
		t.Fatalf("version/size = %d/%d", version, len(modules))
	}
	// Finder patterns: dark corners and core, light ring.
	if !modules[0][0] || !modules[0][6] || !modules[3][3] || modules[1][1] {
		t.Fatal("top-left finder pattern wrong")
	}
	size := len(modules)
	if !modules[0][size-1] || !modules[size-1][0] {
		t.Fatal("other finder corners wrong")
	}
	// Timing pattern alternates.
	if !modules[6][8] || modules[6][9] {
		t.Fatal("timing pattern wrong")
	}
	// Deterministic: same payload, same matrix.
	again, _, _ := EncodeQR("https://go.example.com/r/AbC1234")
	for y := range modules {
		for x := range modules[y] {
			if modules[y][x] != again[y][x] {
				t.Fatal("QR encoding not deterministic")
			}
		}
	}
	// Different payload differs; overlong payload is an error.
	other, _, _ := EncodeQR("https://go.example.com/r/XyZ9999")
	same := true
	for y := range modules {
		for x := range modules[y] {
			if modules[y][x] != other[y][x] {
				same = false
			}
		}
	}
	if same {
		t.Fatal("different payloads produced identical QR")
	}
	if _, _, err := EncodeQR(strings.Repeat("a", qrMaxPayload+1)); err == nil {
		t.Fatal("overlong QR payload accepted")
	}
	svg, _, err := QRSVG("https://go.example.com/r/AbC1234")
	if err != nil || !strings.Contains(svg, "<svg") || !strings.Contains(svg, "<path") {
		t.Fatalf("svg = %v %q", err, svg[:min(80, len(svg))])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func TestLinkLifecycleAndAbuse(t *testing.T) {
	svc := testService(t)
	if svc.coll == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("proj", "key1")
	out, err := svc.create(owner, []byte(`{"target":"https://example.com/landing","code":"promo1"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if json.Unmarshal(out, &resp) != nil || resp["short_url"] != "https://go.example.com/r/promo1" {
		t.Fatalf("create = %s", out)
	}
	// Duplicate custom code conflicts; phishing target rejected.
	if _, err := svc.create(owner, []byte(`{"target":"https://example.com/x","code":"promo1"}`)); err == nil {
		t.Fatal("duplicate code accepted")
	}
	if _, err := svc.create(owner, []byte(`{"target":"http://example.com"}`)); err == nil {
		t.Fatal("http target accepted")
	}
	// Another owner cannot read or disable it.
	other := ctxFor("other", "key2")
	if _, err := svc.get(other, []byte(`{"code":"promo1"}`)); err == nil {
		t.Fatal("cross-owner get accepted")
	}
	if _, err := svc.disable(other, []byte(`{"code":"promo1"}`)); err == nil {
		t.Fatal("cross-owner disable accepted")
	}
	// Redirect counts and 302s.
	mux := http.NewServeMux()
	mux.Handle("GET /r/{code}", svc.RedirectHandler())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/r/promo1", nil))
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "https://example.com/landing" {
		t.Fatalf("redirect = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	out, err = svc.statsEndpoint(owner, []byte(`{"code":"promo1"}`))
	if err != nil || !strings.Contains(string(out), `"clicks":1`) {
		t.Fatalf("stats = %s %v", out, err)
	}
	// QR points at the short link (dynamic).
	out, err = svc.qr(owner, []byte(`{"code":"promo1"}`))
	if err != nil || !strings.Contains(string(out), "https://go.example.com/r/promo1") {
		t.Fatalf("qr = %s %v", out, err)
	}
	// Owner cannot report own link; two distinct reporters cut it.
	if _, err := svc.report(owner, []byte(`{"code":"promo1"}`)); err == nil {
		t.Fatal("own-link report accepted")
	}
	if _, err := svc.report(other, []byte(`{"code":"promo1"}`)); err != nil {
		t.Fatal(err)
	}
	third := ctxFor("third", "key3")
	out, err = svc.report(third, []byte(`{"code":"promo1"}`))
	if err != nil || !strings.Contains(string(out), `"cut":true`) {
		t.Fatalf("abuse cut = %s %v", out, err)
	}
	// Same reporter again does not double-count.
	out, err = svc.report(third, []byte(`{"code":"promo1"}`))
	if err != nil || !strings.Contains(string(out), `"reports":2`) {
		t.Fatalf("double report = %s %v", out, err)
	}
	// Cut link no longer redirects.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/r/promo1", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cut link redirect = %d", rec.Code)
	}
	// Operator restores; consumer cannot use the internal endpoint.
	if _, err := svc.abuseEnable(owner, []byte(`{"code":"promo1","reason":"reviewed"}`)); err == nil {
		t.Fatal("consumer abuse-enable accepted")
	}
	op := core.WithCaller(context.Background(), core.Caller{Operator: "op1", Role: "admin"})
	if _, err := svc.abuseEnable(op, []byte(`{"code":"promo1","reason":"reviewed ok"}`)); err != nil {
		t.Fatal(err)
	}
	_ = time.Now
}
