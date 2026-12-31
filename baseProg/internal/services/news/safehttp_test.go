package news

import (
	"baseprog/internal/platform/safehttp"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type mapResolver map[string]net.IP

func (r mapResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	if ip := r[host]; ip != nil {
		return []net.IPAddr{{IP: ip}}, nil
	}
	return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
}

func fixtureSafeClient(t *testing.T, server *httptest.Server, resolver mapResolver) *safeHTTPClient {
	t.Helper()
	return safehttp.NewClientForTest(safeHTTPConfig{Timeout: time.Second}, safehttp.TestSeams{
		Resolver: resolver, StrictPolicy: true,
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		}})
}

func TestSafeHTTPRejectsUnsafeURLs(t *testing.T) {
	client := safehttp.NewClientForTest(safeHTTPConfig{}, safehttp.TestSeams{Resolver: mapResolver{"private.test": net.ParseIP("127.0.0.1")}, StrictPolicy: true})
	for _, raw := range []string{"file:///etc/passwd", "http://user:pass@example.com/", "http://example.com:8080/", "http://private.test/"} {
		u, _ := url.Parse(raw)
		if err := client.ValidateURL(context.Background(), u); err == nil {
			t.Fatalf("validateURL(%q) unexpectedly succeeded", raw)
		}
	}
}

func TestSafeHTTPRedirectRevalidatesDestination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://private.test/secret", http.StatusFound)
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34"), "private.test": net.ParseIP("127.0.0.1")})
	if _, err := client.Get(context.Background(), "http://public.test/start", 1024); err == nil {
		t.Fatal("redirect to private address was allowed")
	}
}

func TestSafeHTTPBodyLimitAndSuccess(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		if r.URL.Path == "/large" {
			w.Write([]byte(strings.Repeat("x", 20)))
			return
		}
		w.Write([]byte("ok"))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"public.test": net.ParseIP("93.184.216.34")})
	resp, err := client.Get(context.Background(), "http://public.test/ok", 10)
	if err != nil || string(resp.Body) != "ok" {
		t.Fatalf("Get success = %q, %v", resp.Body, err)
	}
	if _, err := client.Get(context.Background(), "http://public.test/large", 10); err == nil {
		t.Fatal("oversize response was accepted")
	}
}

func TestSafeRequestErrorDoesNotLeakQuerySecrets(t *testing.T) {
	err := safeRequestError(&url.Error{Op: "Get", URL: "https://api.example.test/?apiKey=very-secret", Err: errors.New("dial failed")})
	if strings.Contains(err.Error(), "very-secret") || strings.Contains(err.Error(), "apiKey") {
		t.Fatalf("request error leaked URL query: %v", err)
	}
}
