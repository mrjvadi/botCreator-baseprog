package news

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

const (
	maxDocumentBytes = 5 << 20
	maxImageBytes    = 10 << 20
)

type hostResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type safeHTTPConfig struct {
	Timeout      time.Duration
	UserAgent    string
	Resolver     hostResolver
	Dialer       *net.Dialer
	DialContext  func(context.Context, string, string) (net.Conn, error)
	AllowPrivate bool // tests only; production constructors never set this
	AllowAnyPort bool // tests only; production constructors never set this
}

type safeHTTPClient struct {
	client       *http.Client
	userAgent    string
	resolver     hostResolver
	dial         func(context.Context, string, string) (net.Conn, error)
	allowPrivate bool
	allowAnyPort bool
}

func newSafeHTTPClient(cfg safeHTTPConfig) *safeHTTPClient {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "BaseProgNewsBot/1.0 (+https://example.invalid/news-crawler)"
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
	s := &safeHTTPClient{userAgent: cfg.UserAgent, resolver: cfg.Resolver, dial: cfg.DialContext, allowPrivate: cfg.AllowPrivate, allowAnyPort: cfg.AllowAnyPort}
	transport := &http.Transport{Proxy: nil, DialContext: s.dialContext, TLSHandshakeTimeout: cfg.Timeout}
	s.client = &http.Client{Transport: transport, Timeout: cfg.Timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("news http: too many redirects")
		}
		return s.validateURL(req.Context(), req.URL)
	}}
	return s
}

func (s *safeHTTPClient) validateURL(ctx context.Context, u *url.URL) error {
	if u == nil || (u.Scheme != "http" && u.Scheme != "https") {
		return errors.New("news http: only http and https are allowed")
	}
	if u.User != nil {
		return errors.New("news http: URL credentials are not allowed")
	}
	if u.Hostname() == "" {
		return errors.New("news http: missing hostname")
	}
	port := u.Port()
	if !s.allowAnyPort && port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")) {
		return errors.New("news http: non-standard ports are not allowed")
	}
	addrs, err := s.resolver.LookupIPAddr(ctx, u.Hostname())
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("news http: resolve host: %w", err)
	}
	for _, addr := range addrs {
		if !s.allowPrivate && blockedIP(addr.IP) {
			return fmt.Errorf("news http: blocked address for host %q", u.Hostname())
		}
	}
	return nil
}

func (s *safeHTTPClient) dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	u := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	if port == "443" {
		u.Scheme = "https"
	}
	if err := s.validateURL(ctx, u); err != nil {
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
	return nil, fmt.Errorf("news http: no permitted address for %q: %w", host, err)
}

func blockedIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	for _, cidr := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "2001:db8::/32", "2001:10::/28"} {
		_, block, _ := net.ParseCIDR(cidr)
		if block.Contains(ip) {
			return true
		}
	}
	return false
}

type safeResponse struct {
	Body        []byte
	ContentType string
	FinalURL    *url.URL
}

type httpStatusError struct{ status int }

func (e httpStatusError) Error() string {
	return fmt.Sprintf("news http: unexpected status %d", e.status)
}

func safeRequestError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	return fmt.Errorf("news http: request failed: %w", err)
}

func (s *safeHTTPClient) Resolve(ctx context.Context, rawURL string) (*url.URL, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("news http: parse URL: %w", err)
	}
	if err := s.validateURL(ctx, u); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", s.userAgent)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, safeRequestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusMethodNotAllowed {
		return u, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return nil, httpStatusError{status: resp.StatusCode}
	}
	return resp.Request.URL, nil
}

func (s *safeHTTPClient) Get(ctx context.Context, rawURL string, limit int64) (safeResponse, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return safeResponse{}, fmt.Errorf("news http: parse URL: %w", err)
	}
	if err := s.validateURL(ctx, u); err != nil {
		return safeResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return safeResponse{}, err
	}
	req.Header.Set("User-Agent", s.userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/rss+xml,application/atom+xml,application/json,image/*;q=0.8")
	resp, err := s.client.Do(req)
	if err != nil {
		return safeResponse{}, safeRequestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return safeResponse{}, httpStatusError{status: resp.StatusCode}
	}
	if limit <= 0 {
		limit = maxDocumentBytes
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return safeResponse{}, err
	}
	if int64(len(body)) > limit {
		return safeResponse{}, fmt.Errorf("news http: response exceeds %s bytes", strconv.FormatInt(limit, 10))
	}
	return safeResponse{Body: body, ContentType: strings.ToLower(resp.Header.Get("Content-Type")), FinalURL: resp.Request.URL}, nil
}
