// Package safehttp is the one SSRF-safe fetcher for user-supplied URLs
// (LAW-BASEPROG-SAFEHTTP-01..04): http/https only, no URL credentials,
// standard ports only, private/reserved addresses blocked at validate
// and dial time, redirects re-validated with no https->http downgrade,
// hard response-size cap inside the package. News and CDN both use
// this; no second copy.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const MaxDocumentBytes = 5 << 20

// MaxResponseBytes is the hard cap no caller can raise (A2-P1-05).
const MaxResponseBytes = 25 << 20

type HostResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

// Config is the production constructor surface: it has no
// AllowPrivate/AllowAnyPort relaxation (SAFEHTTP-04). Resolver and
// DialContext are test seams only; they cannot bypass the blocked-IP
// check, which runs on every resolved address before dialing the
// pinned IP. Production call sites set only Timeout/UserAgent, and a
// scan test enforces that.
type Config struct {
	Timeout     time.Duration
	UserAgent   string
	Resolver    HostResolver
	Dialer      *net.Dialer
	DialContext func(context.Context, string, string) (net.Conn, error)
}

type Client struct {
	client       *http.Client
	userAgent    string
	resolver     HostResolver
	dial         func(context.Context, string, string) (net.Conn, error)
	allowPrivate bool
	allowAnyPort bool
}

func NewClient(cfg Config) *Client { return newClient(cfg, false, false) }

// NewClientForTest is the relaxed constructor for tests against a
// local httptest server only. It is never wired from configuration
// or environment; a scan test fails if production code references it.
func NewClientForTest(cfg Config) *Client { return newClient(cfg, true, true) }

func newClient(cfg Config, allowPrivate, allowAnyPort bool) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Timeout > 60*time.Second {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "BaseProg/1.0 (+https://example.invalid/crawler)"
	}
	if cfg.Resolver == nil {
		cfg.Resolver = net.DefaultResolver
	}
	if cfg.Dialer == nil {
		cfg.Dialer = &net.Dialer{Timeout: cfg.Timeout}
	}
	if cfg.DialContext == nil {
		cfg.DialContext = cfg.Dialer.DialContext
	}
	s := &Client{userAgent: cfg.UserAgent, resolver: cfg.Resolver, dial: cfg.DialContext, allowPrivate: allowPrivate, allowAnyPort: allowAnyPort}
	transport := &http.Transport{Proxy: nil, DialContext: s.dialContext, TLSHandshakeTimeout: cfg.Timeout}
	s.client = &http.Client{Transport: transport, Timeout: cfg.Timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("safehttp: too many redirects")
		}
		// No downgrade: an https URL never redirects to http.
		if len(via) > 0 && via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme == "http" {
			return errors.New("safehttp: https to http redirect downgrade is not allowed")
		}
		return s.ValidateURL(req.Context(), req.URL)
	}}
	return s
}

func (s *Client) ValidateURL(ctx context.Context, u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("safehttp: only http and https are allowed")
	}
	if u.User != nil {
		return errors.New("safehttp: URL credentials are not allowed")
	}
	if u.Hostname() == "" {
		return errors.New("safehttp: missing hostname")
	}
	host := strings.ToLower(u.Hostname())
	if !s.allowPrivate && (host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal")) {
		return errors.New("safehttp: local hostname is not allowed")
	}
	port := u.Port()
	if !s.allowAnyPort && port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")) {
		return errors.New("safehttp: non-standard ports are not allowed")
	}
	addrs, err := s.resolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("safehttp: resolve host: %w", err)
	}
	for _, addr := range addrs {
		if !s.allowPrivate && blockedIP(addr.IP) {
			return fmt.Errorf("safehttp: blocked address for host %q", u.Hostname())
		}
	}
	return nil
}

func (s *Client) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	u := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	if port == "443" {
		u.Scheme = "https"
	}
	if err := s.ValidateURL(ctx, u); err != nil {
		return nil, err
	}
	addrs, err := s.resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	for _, addr := range addrs {
		if !s.allowPrivate && blockedIP(addr.IP) {
			continue
		}
		conn, dialErr := s.dial(ctx, network, net.JoinHostPort(addr.IP.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		err = dialErr
	}
	return nil, fmt.Errorf("safehttp: no permitted address for %q: %w", host, err)
}

func blockedIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4 // IPv4-mapped/compatible forms judged as IPv4
	}
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"2001:db8::/32", "2001:10::/28", "2001::/32", // Teredo
		"2002::/16",                      // 6to4
		"64:ff9b::/96", "64:ff9b:1::/48", // NAT64
		"fec0::/10", // site-local (deprecated)
		"100::/64",  // discard-only
	} {
		_, block, _ := net.ParseCIDR(cidr)
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

type Response struct {
	Body        []byte
	ContentType string
	FinalURL    *url.URL
}

type HTTPStatusError struct{ Status int }

func (e HTTPStatusError) Error() string {
	return fmt.Sprintf("safehttp: unexpected status %d", e.Status)
}

func RequestError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("safehttp: request failed: %w", err)
}

func (s *Client) Resolve(ctx context.Context, rawURL string) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("safehttp: parse URL: %w", err)
	}
	if err := s.ValidateURL(ctx, u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.userAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, RequestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusMethodNotAllowed {
		return u, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, HTTPStatusError{Status: resp.StatusCode}
	}
	return resp.Request.URL, nil
}

func (s *Client) Get(ctx context.Context, rawURL string, limit int64) (Response, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return Response{}, fmt.Errorf("safehttp: parse URL: %w", err)
	}
	if err := s.ValidateURL(ctx, u); err != nil {
		return Response{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Response{}, err
	}
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/rss+xml,application/atom+xml,application/json,image/*;q=0.8")
	resp, err := s.client.Do(req)
	if err != nil {
		return Response{}, RequestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Response{}, HTTPStatusError{Status: resp.StatusCode}
	}
	if limit <= 0 {
		limit = MaxDocumentBytes
	}
	if limit > MaxResponseBytes {
		limit = MaxResponseBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return Response{}, err
	}
	if int64(len(body)) > limit {
		return Response{}, fmt.Errorf("safehttp: response exceeds %s bytes", strconv.FormatInt(limit, 10))
	}
	return Response{Body: body, ContentType: strings.ToLower(resp.Header.Get("Content-Type")), FinalURL: resp.Request.URL}, nil
}
