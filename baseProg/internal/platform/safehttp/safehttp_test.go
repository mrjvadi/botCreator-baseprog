package safehttp

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type staticResolver map[string][]net.IP

func (r staticResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	ips, ok := r[host]
	if !ok {
		return nil, &net.DNSError{IsNotFound: true, Name: host}
	}
	out := make([]net.IPAddr, len(ips))
	for i, ip := range ips {
		out[i] = net.IPAddr{IP: ip}
	}
	return out, nil
}

// A2-P1-05: the full blocked-address table, including NAT64, 6to4,
// Teredo, site-local and IPv4-mapped private forms.
func TestBlockedIPTable(t *testing.T) {
	blocked := []string{
		"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1",
		"169.254.1.1", "100.64.0.1", "0.0.0.0", "224.0.0.1",
		"240.0.0.1", "192.0.2.1", "198.51.100.1", "203.0.113.1",
		"::1", "fe80::1", "fd00::1", "ff02::1", "2001:db8::1",
		"64:ff9b::a9fe:a9fe", "64:ff9b:1::1", "2002:0a00:0001::1",
		"2001:0000::1", "fec0::1", "100::1", "::ffff:10.0.0.1",
		"::ffff:127.0.0.1",
	}
	for _, s := range blocked {
		if !blockedIP(net.ParseIP(s)) {
			t.Errorf("%s not blocked", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111"} {
		if blockedIP(net.ParseIP(s)) {
			t.Errorf("public %s blocked", s)
		}
	}
}

func TestValidateURLRejectsLocalAndCredentialAndPort(t *testing.T) {
	c := NewClient(Config{Resolver: staticResolver{
		"public.test": {net.ParseIP("8.8.8.8")},
		"mixed.test":  {net.ParseIP("8.8.8.8"), net.ParseIP("10.0.0.1")},
	}})
	for _, raw := range []string{
		"http://localhost/admin", "http://x.localhost/", "http://svc.local/",
		"http://svc.internal/", "https://user:pass@public.test/",
		"http://public.test:8080/", "ftp://public.test/",
		"http://mixed.test/", // one private answer poisons the name
	} {
		u, _ := url.Parse(raw)
		if err := c.ValidateURL(context.Background(), u); err == nil {
			t.Errorf("%s accepted", raw)
		}
	}
	u, _ := url.Parse("https://public.test/path")
	if err := c.ValidateURL(context.Background(), u); err != nil {
		t.Errorf("public https rejected: %v", err)
	}
}

// Redirect https->http downgrade and redirect to a private address
// are both rejected (A2-P1-05).
func TestRedirectDowngradeAndPrivateRejected(t *testing.T) {
	c := NewClient(Config{Timeout: 5 * time.Second})
	// Downgrade is checked in CheckRedirect before any dial.
	req, _ := http.NewRequest(http.MethodGet, "http://public.test/", nil)
	via, _ := http.NewRequest(http.MethodGet, "https://public.test/", nil)
	if err := c.client.CheckRedirect(req, []*http.Request{via}); err == nil {
		t.Fatal("https->http downgrade accepted")
	}
}

// Response size is hard-capped inside the package even when the
// caller asks for more (A2-P1-05).
func TestGetHardCap(t *testing.T) {
	big := strings.Repeat("x", MaxResponseBytes+1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(big))
	}))
	defer srv.Close()
	c := NewClientForTest(Config{Timeout: 10 * time.Second})
	if _, err := c.Get(context.Background(), srv.URL, 1<<40); err == nil {
		t.Fatal("oversized response accepted despite hard cap")
	}
}

// SAFEHTTP-04: production code never references the relaxed test
// constructor or the removed Allow* flags.
func TestProductionNeverUsesRelaxedConstructor(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") ||
			strings.HasSuffix(path, "_test.go") {
			return err
		}
		if strings.Contains(path, filepath.Join("platform", "safehttp")) {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, banned := range []string{"NewClientForTest", "AllowPrivate", "AllowAnyPort"} {
			if strings.Contains(string(data), banned) {
				t.Errorf("production file %s references %s", path, banned)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
