package providerhttp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidBaseKnownHostsOnly(t *testing.T) {
	if !ValidBase("https://api.example.com/v1", "api.example.com") {
		t.Fatal("known https rejected")
	}
	for _, raw := range []string{
		"http://api.example.com/v1", "https://api.example.com.evil.com/v1",
		"https://evilapi.example.com/v1", "https://user@api.example.com/v1",
		"ftp://api.example.com/v1", "",
	} {
		if ValidBase(raw, "api.example.com") {
			t.Fatalf("accepted %q", raw)
		}
	}
	if !ValidBase("http://127.0.0.1:8080", "api.example.com") {
		t.Fatal("loopback fixture rejected")
	}
	if ValidURL("javascript:alert(1)", "api.example.com") != "" {
		t.Fatal("javascript URL accepted")
	}
}

func TestClientRefusesCrossHostRedirect(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer other.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	}))
	defer first.Close()
	if _, err := Client(nil).Get(first.URL); err == nil {
		t.Fatal("cross-host redirect followed")
	}
	if got := RetryAfter(http.Header{"Retry-After": {"9999"}}); got != 5*time.Second {
		t.Fatalf("RetryAfter cap = %v", got)
	}
	if got := RetryAfter(http.Header{"Retry-After": {"-3"}}); got != 0 {
		t.Fatalf("RetryAfter negative = %v", got)
	}
}
