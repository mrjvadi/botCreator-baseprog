// Package providerhttp is the one shared guard for configured external
// provider bases (E2-P1-09, E2-P2-11, E2-P2-14): https only on a known
// host (http only on loopback for a local fixture), same-host redirects
// only, bounded timeout and bounded Retry-After. A provider key or user
// data never travels to an unknown destination.
package providerhttp

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// ValidBase reports whether raw is https on one of hosts (exact host or
// a ".suffix" entry) with no embedded credentials, or http on loopback.
func ValidBase(raw string, hosts ...string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if u.Scheme == "http" {
		return host == "localhost" || host == "127.0.0.1" || host == "::1"
	}
	if u.Scheme != "https" {
		return false
	}
	for _, known := range hosts {
		known = strings.ToLower(known)
		if strings.HasPrefix(known, ".") {
			if strings.HasSuffix(host, known) && host != strings.TrimPrefix(known, ".") {
				return true
			}
		} else if host == known {
			return true
		}
	}
	return false
}

// ValidURL is ValidBase for a provider-returned URL that will be stored
// and served: https on a known host only, no loopback, no whitespace.
func ValidURL(raw string, hosts ...string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t\r\n<>\"'") {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !ValidBase(raw, hosts...) {
		return ""
	}
	return raw
}

// Client returns a copy of c (or a fresh client) with a bounded timeout
// and same-host-only redirects, whatever the caller configured.
func Client(c *http.Client) *http.Client {
	out := &http.Client{}
	if c != nil {
		clone := *c
		out = &clone
	}
	if out.Timeout <= 0 {
		out.Timeout = 15 * time.Second
	}
	if out.Timeout > 60*time.Second {
		out.Timeout = 60 * time.Second
	}
	out.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return fmt.Errorf("providerhttp: too many redirects")
		}
		if !strings.EqualFold(req.URL.Host, via[0].URL.Host) || req.URL.Scheme != via[0].URL.Scheme {
			return fmt.Errorf("providerhttp: cross-host redirect refused")
		}
		return nil
	}
	return out
}

// RetryAfter parses a Retry-After seconds header capped at 5s; a
// negative or absurd value never stalls a cycle (E2-P2-11).
func RetryAfter(h http.Header) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || seconds <= 0 {
		return 0
	}
	if seconds > 5 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}

// Wait sleeps d or until ctx is done.
func Wait(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
