package links

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	platformconfig "baseprog/internal/platform/config"
)

// Round 2 (checkpoint 104): trailing-dot and subdomain
// shorteners, hex/octal/numeric IP hosts, underscore and
// edge-hyphen labels and double dots are refused; the reporter
// is the owner, not the key; an invalid public domain is
// treated as not configured.
func TestRound2ValidateTarget(t *testing.T) {
	bad := []string{
		"https://bit.ly./abc",
		"https://www.bit.ly/abc",
		"https://go.bit.ly/abc",
		"https://0x7f.0.0.1/x",
		"https://0x7f000001.example.com/x",
		"https://0177.0.0.1/x",
		"https://2130706433.1/x",
		"https://127.1/x",
		"https://exa_mple.com/x",
		"https://-example.com/x",
		"https://example-.com/x",
		"https://example..com/x",
		"https://.example.com/x",
		"https://example.com./../x", // trailing dot normalizes, path stays: actually host is fine
	}
	// The last entry has a valid host after normalization; check
	// it separately below instead of in the bad list.
	bad = bad[:len(bad)-1]
	for _, u := range bad {
		if _, err := ValidateTarget(u); err == nil {
			t.Errorf("bad target accepted: %s", u)
		}
	}
	got, err := ValidateTarget("https://Example.COM./page")
	if err != nil || got != "https://example.com/page" {
		t.Fatalf("trailing-dot public host = %q %v", got, err)
	}
	if _, err := ValidateTarget("https://sub.example.co.ir/a?b=1"); err != nil {
		t.Fatalf("good target refused: %v", err)
	}
}

func TestRound2ReporterIsOwner(t *testing.T) {
	svc := testService(t)
	if svc.coll == nil {
		t.Skip("mongo not reachable (set MONGO_TEST_URL)")
	}
	owner := ctxFor("linkowner", "key1")
	out, err := svc.create(owner, []byte(`{"target":"https://example.com/page"}`))
	if err != nil {
		t.Fatal(err)
	}
	var view map[string]any
	if json.Unmarshal(out, &view) != nil {
		t.Fatalf("create = %s", out)
	}
	code := view["code"].(string)
	// The owner with a second key still cannot report own link.
	if _, err := svc.report(ctxFor("linkowner", "key2"),
		[]byte(`{"code":"`+code+`"}`)); err == nil {
		t.Fatal("owner reported own link with second key")
	}
	// One reporter owner with 3 keys counts once; threshold is
	// 2 in testService, so the link must stay active.
	for _, key := range []string{"k1", "k2", "k3"} {
		out, err = svc.report(ctxFor("reporter", key), []byte(`{"code":"`+code+`"}`))
		if err != nil {
			t.Fatal(err)
		}
	}
	if !strings.Contains(string(out), `"reports":1`) ||
		!strings.Contains(string(out), `"status":"active"`) {
		t.Fatalf("3 keys of one owner counted more than once: %s", out)
	}
	// A second distinct owner reaches the threshold and cuts it.
	out, err = svc.report(ctxFor("reporter2", "k1"), []byte(`{"code":"`+code+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"reports":2`) ||
		!strings.Contains(string(out), `"status":"abuse_disabled"`) {
		t.Fatalf("second owner did not cut link: %s", out)
	}
	_ = context.Background
}

func TestRound2InvalidPublicDomainNotConfigured(t *testing.T) {
	for _, base := range []string{
		"https://192.168.1.5", "https://go.example.com/sub",
		"https://go.example.com?x=1", "https://go.example.com#x",
	} {
		svc := New(Config{LinksConfig: platformconfig.LinksConfig{
			PublicBaseURL: base, DailyUnitCap: 10, MaxLinksPerOwner: 10,
			StatsRetentionDays: 90, AbuseReportThreshold: 3,
		}})
		if short, reason := svc.shortURL("AbC1234"); short != "" ||
			reason != "public_domain_not_configured" {
			t.Fatalf("base %q short=%q reason=%q", base, short, reason)
		}
	}
}
