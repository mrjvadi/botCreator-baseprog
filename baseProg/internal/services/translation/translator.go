// Package translation implements a privacy-aware text translation and
// language-detection service. It is a thin, redacting front for a
// swappable Translator adapter (LibreTranslate by default; Google Cloud
// Translation and DeepL are available with operator-provided credentials).
//
// Privacy contract (see plans/013-translation-service.md): request/source
// text, translated text, and provider API keys must never appear in logs,
// returned errors, or published events. Every error constructed in this
// package is deliberately shaped to carry only sizes, counts, provider
// names, and HTTP status codes — never provider payloads or request text.
package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// TranslateResult is what a Translator adapter returns for one segment.
// DetectedLanguage/Confidence are populated only when the provider
// performed detection as part of the call (e.g. source was "auto").
type TranslateResult struct {
	TranslatedText   string  `json:"translated_text"`
	DetectedLanguage string  `json:"detected_language,omitempty"`
	Confidence       float64 `json:"confidence,omitempty"`
}

// DetectResult is the outcome of a standalone language-detection call.
// Detection always comes from the provider — this package never infers a
// language from a locale, header, or other heuristic.
type DetectResult struct {
	Language   string
	Confidence float64
}

// Language is one entry of a provider's supported-language catalog.
type Language struct {
	Code string `json:"code"`
	Name string `json:"name,omitempty"`
}

// Translator is the adapter interface every provider implements. All
// three methods take raw text and must never log it, include it in a
// returned error, or persist it beyond the lifetime of the call.
type Translator interface {
	Name() string
	Translate(ctx context.Context, text, source, target string) (TranslateResult, error)
	Detect(ctx context.Context, text string) (DetectResult, error)
	Languages(ctx context.Context) ([]Language, error)
}

// errProviderNotConfigured means the selected provider has no usable
// endpoint/credential — a server misconfiguration, not a bad request.
var errProviderNotConfigured = errors.New("translation provider is not configured")

// errProviderBadResponse means the provider replied with something this
// adapter couldn't parse into the expected shape. Deliberately generic:
// it must never be built from the actual response body.
var errProviderBadResponse = errors.New("translation provider returned an unexpected response")

// providerRequestFailed builds a redacted error for a failed HTTP call. It
// carries only the provider name and, when known, the HTTP status code —
// never the response body, never request text, and never the request URL
// (some providers, e.g. Google Cloud Translation, pass their API key as a
// query parameter, so a raw *url.Error must never be surfaced as-is).
func providerRequestFailed(provider string, status int) error {
	if status > 0 {
		return fmt.Errorf("translation provider %s request failed: status %d", provider, status)
	}
	return fmt.Errorf("translation provider %s request failed", provider)
}

// maxProviderResponseBytes bounds how much of a provider's response this
// package will ever read into memory — a defensive limit against a
// misbehaving or malicious endpoint, independent of the request-side size
// limits enforced on caller input.
const maxProviderResponseBytes = 2 << 20

// providerHTTPClient is the shared request/retry/redaction machinery used
// by every adapter (LibreTranslate, Google, DeepL) so the "never log or
// leak provider payloads" rule is enforced in exactly one place rather
// than reimplemented per adapter.
type providerHTTPClient struct {
	http      *http.Client
	retries   int
	retryBase time.Duration
	name      string
}

// buildRequestFunc constructs a fresh *http.Request for one attempt. It is
// a closure (not a prebuilt *http.Request) because a request body reader
// can only be consumed once — bounded retries need a new one each time.
type buildRequestFunc func(ctx context.Context) (*http.Request, error)

// doJSON sends the request built by build, reads a bounded response body,
// and decodes it into out on 2xx. Every error path returns a redacted
// error — see providerRequestFailed/errProviderBadResponse — regardless
// of what the provider actually said. Retries a bounded number of times
// on network errors, 429, and 5xx; 4xx responses are not retried.
func (c *providerHTTPClient) doJSON(ctx context.Context, build buildRequestFunc, out any) error {
	attempts := c.retries + 1
	if attempts < 1 {
		attempts = 1
	}
	var lastErr error
	var retryAfter time.Duration
	for attempt := 0; attempt < attempts; attempt++ {
		req, err := build(ctx)
		if err != nil {
			return fmt.Errorf("translation provider %s: invalid request", c.name)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Deliberately discard err itself: for providers that embed
			// credentials in the request URL, the *url.Error http.Client
			// returns carries that full URL in its Error() string.
			lastErr = providerRequestFailed(c.name, 0)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxProviderResponseBytes+1))
			resp.Body.Close()
			switch {
			case readErr != nil:
				lastErr = providerRequestFailed(c.name, resp.StatusCode)
			case len(body) > maxProviderResponseBytes:
				return errProviderBadResponse // oversize is never retried
			case resp.StatusCode >= 200 && resp.StatusCode < 300:
				if err := json.Unmarshal(body, out); err != nil {
					return errProviderBadResponse
				}
				return nil
			default:
				retryAfter = parseRetryAfter(resp.Header.Get("Retry-After"))
				lastErr = providerRequestFailed(c.name, resp.StatusCode)
				if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
					return lastErr
				}
			}
		}
		if attempt < attempts-1 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 200 * time.Millisecond
			}
			delay *= time.Duration(1 << attempt)
			if retryAfter > delay {
				delay = retryAfter
			}
			if delay > 30*time.Second {
				delay = 30 * time.Second
			}
			// Small deterministic jitter spread from the attempt
			// count avoids synchronized retries without randomness
			// in tests.
			delay += time.Duration(attempt+1) * 17 * time.Millisecond
			if err := waitContext(ctx, delay); err != nil {
				return err
			}
			retryAfter = 0
		}
	}
	return lastErr
}

// parseRetryAfter reads a delta-seconds Retry-After, capped by the
// caller; an HTTP-date or junk value is ignored.
func parseRetryAfter(raw string) time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || secs <= 0 {
		return 0
	}
	return time.Duration(secs) * time.Second
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// jsonBody marshals v (a small request struct/map with no secrets logged
// anywhere near it) into a reusable byte slice for buildRequestFunc
// closures to wrap in a fresh bytes.Reader per attempt.
func jsonBody(v any) ([]byte, error) { return json.Marshal(v) }

func newJSONRequest(ctx context.Context, method, url string, payload []byte) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	return req, nil
}
