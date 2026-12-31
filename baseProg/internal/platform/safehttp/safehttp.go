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

// HostResolver is a test seam only: it can be supplied solely
// through NewClientForTest, never through the production Config
// (SAFEHTTP-04, A2-P1-05 round 2).
type HostResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

// Config is the whole production constructor surface: timeout and
// user agent only. There is deliberately no Resolver, Dialer or
// DialContext injection and no AllowPrivate/AllowAnyPort relaxation:
// an injected dialer that ignores the pinned IP reached loopback
// through the production constructor. Injection exists only inside
// this package's tests via the unexported options below.
type Config struct {
	Timeout   time.Duration
	UserAgent string
}

type clientOptions struct {
	resolver     HostResolver
	dial         func(context.Context, string, string) (net.Conn, error)
	allowPrivate bool
	allowAnyPort bool
}

type Client struct {
	client       *http.Client
	userAgent    string
	resolver     HostResolver
	dial         func(context.Context, string, string) (net.Conn, error)
	allowPrivate bool
	allowAnyPort bool
}

func NewClient(cfg Config) *Client { return newClient(cfg, clientOptions{}) }

// TestSeams are resolver/dial injection for tests only. They are
// accepted solely by NewClientForTest; the production constructor
// has no such surface, and a production scan test fails if any
// production file references NewClientForTest or TestSeams.
type TestSeams struct {
	Resolver    HostResolver
	DialContext func(context.Context, string, string) (net.Conn, error)
	// StrictPolicy keeps the production private/port policy while
	// injecting a fake resolver/dialer, so tests can prove the
	// strict policy (rebinding, redirect to private) without DNS.
	StrictPolicy bool
}

// NewClientForTest is the relaxed constructor for tests against a
// local httptest server only. It is never wired from configuration
// or environment.
func NewClientForTest(cfg Config, seams ...TestSeams) *Client {
	opts := clientOptions{allowPrivate: true, allowAnyPort: true}
	if len(seams) > 0 {
		opts.resolver = seams[0].Resolver
		opts.dial = seams[0].DialContext
		if seams[0].StrictPolicy {
			opts.allowPrivate = false
			opts.allowAnyPort = false
		}
	}
	return newClient(cfg, opts)
}

func newClient(cfg Config, opts clientOptions) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.Timeout > 60*time.Second {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "BaseProg/1.0 (+https://example.invalid/crawler)"
	}
	if opts.resolver == nil {
		opts.resolver = net.DefaultResolver
	}
	if opts.dial == nil {
		opts.dial = (&net.Dialer{Timeout: cfg.Timeout}).DialContext
	}
	s := &Client{userAgent: cfg.UserAgent, resolver: opts.resolver, dial: opts.dial, allowPrivate: opts.allowPrivate, allowAnyPort: opts.allowAnyPort}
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

// blockedCIDRs is the special-purpose table (IANA IPv4/IPv6
// special-purpose registries) beyond the net.IP predicates:
// documentation, benchmarking, discard, NAT64, 6to4, Teredo,
// ORCHID, site-local and the deprecated 6to4 relay (A2-P1-05).
// The globally-reachable anycast infrastructure ranges are blocked
// too (round 3): the registry marks 192.175.48.0/24 (Direct
// Delegation AS112, RFC 7534), 2001:1::1/128 (PCP anycast,
// RFC 7723), 2001:3::/32 (AMT, RFC 7450), 2001:4:112::/48
// (AS112-v6, RFC 7535) and 2620:4f:8000::/48 (Direct Delegation
// AS112) Globally Reachable, but a user-URL fetcher has no
// legitimate need to reach DNS/PCP/TURN/AMT/AS112 infrastructure,
// the sibling AS112/AMT ranges were already blocked, and the
// policy is fail-closed. 2001::/23 (IETF Protocol Assignments)
// covers the 2001:1::/2001:3::/2001:4:112:: anycasts and future
// assignments in that block; 100:0:0:1::/64 is the dummy prefix.
// The claim is exactly this table plus the predicates, tested
// below — not every address that may be assigned in future.
var blockedCIDRs = func() []*net.IPNet {
	var out []*net.IPNet
	for _, cidr := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24",
		"192.12.109.0/24", "192.31.196.0/24", "192.52.193.0/24",
		"192.88.99.0/24", "192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24",
		"198.97.38.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4",
		"2001::/23",                      // IETF Protocol Assignments: Teredo, benchmarking, PCP/TURN/DNS-SD anycast, AMT, AS112-v6, ORCHID
		"2001:20::/28",                   // ORCHIDv2
		"2001:db8::/32",                  // documentation
		"2002::/16",                      // 6to4
		"3fff::/20",                      // documentation
		"5f00::/16",                      // SRv6 SIDs
		"64:ff9b::/96", "64:ff9b:1::/48", // NAT64
		"fec0::/10",         // site-local (deprecated)
		"100::/64",          // discard-only
		"100:0:0:1::/64",    // dummy prefix
		"2620:4f:8000::/48", // Direct Delegation AS112 anycast
	} {
		_, block, err := net.ParseCIDR(cidr)
		if err == nil {
			out = append(out, block)
		}
	}
	return out
}()

func blockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	// IPv4-mapped (::ffff:a.b.c.d) and IPv4-compatible (::a.b.c.d)
	// forms are judged as the embedded IPv4 address.
	if v4 := embeddedIPv4(ip); v4 != nil {
		ip = v4
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	for _, block := range blockedCIDRs {
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

func embeddedIPv4(ip net.IP) net.IP {
	if v4 := ip.To4(); v4 != nil {
		return v4
	}
	ip16 := ip.To16()
	if ip16 == nil {
		return nil
	}
	for _, b := range ip16[:12] {
		if b != 0 {
			return nil
		}
	}
	// :: and ::1 are handled by the predicates on the original form;
	// every other ::a.b.c.d is the compatible form of a.b.c.d.
	if ip16[12] == 0 && ip16[13] == 0 && ip16[14] == 0 && ip16[15] <= 1 {
		return nil
	}
	return net.IPv4(ip16[12], ip16[13], ip16[14], ip16[15])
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
