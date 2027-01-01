package translation

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// libreTranslateClient talks to a LibreTranslate-compatible endpoint (the
// default, privacy-preferred provider — see plans/013-translation-service.md).
// The endpoint is operator-configured (TRANSLATION_LIBRETRANSLATE_URL) and
// deliberately has no built-in default: defaulting to some third-party
// hosted instance would mean sending user text to a provider with no
// documented data-processing decision, which the plan's privacy contract
// forbids. Until an endpoint is configured, Translate/Detect/Languages all
// return errProviderNotConfigured.
type libreTranslateClient struct {
	baseURL string
	apiKey  string // optional; LibreTranslate instances may require one
	client  *providerHTTPClient
	timeout time.Duration
}

func newLibreTranslateClient(httpClient *http.Client, timeout time.Duration, retries int, baseURL, apiKey string) *libreTranslateClient {
	return &libreTranslateClient{
		baseURL: validatedProviderBaseURL(baseURL),
		apiKey:  apiKey,
		client:  &providerHTTPClient{http: httpClient, retries: retries, retryBase: 200 * time.Millisecond, name: "libretranslate"},
		timeout: timeout,
	}
}

// validatedProviderBaseURL accepts https anywhere and http only on
// loopback (a self-hosted instance on the same host); anything else is
// treated as not configured, so text and keys never travel in clear
// (D2-P1-11). The empty result keeps the fail-closed behavior.
// validatedKnownHostBaseURL is validatedProviderBaseURL plus a known
// host allowlist for hosted providers (google/deepl): a configured
// base on any other https host is treated as not configured, so the
// API key and user text never go to an unknown destination. Loopback
// http stays allowed for local fixtures.
func validatedKnownHostBaseURL(raw string, hosts ...string) string {
	validated := validatedProviderBaseURL(raw)
	if validated == "" {
		return ""
	}
	u, err := url.Parse(validated)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return validated
	}
	for _, known := range hosts {
		if host == known {
			return validated
		}
	}
	return ""
}

func validatedProviderBaseURL(raw string) string {
	raw = strings.TrimRight(strings.TrimSpace(raw), "/")
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil {
		return ""
	}
	if u.Scheme == "https" {
		return raw
	}
	if u.Scheme == "http" {
		switch strings.ToLower(u.Hostname()) {
		case "localhost", "127.0.0.1", "::1":
			return raw
		}
	}
	return ""
}

func (c *libreTranslateClient) Name() string { return "libretranslate" }

// libreTranslateDetection mirrors one element of LibreTranslate's /detect
// response and the "detectedLanguage" object /translate returns when the
// request's source was "auto". Documented shape per LibreTranslate's API
// (https://libretranslate.com/docs — not live-verified in this repo; see
// this package's tests, which run against a fixture server built to this
// contract rather than a real instance).
type libreTranslateDetection struct {
	Confidence float64 `json:"confidence"`
	Language   string  `json:"language"`
}

type libreTranslateTranslateResp struct {
	TranslatedText   string                   `json:"translatedText"`
	DetectedLanguage *libreTranslateDetection `json:"detectedLanguage,omitempty"`
}

func (c *libreTranslateClient) Translate(ctx context.Context, text, source, target string) (TranslateResult, error) {
	if c.baseURL == "" {
		return TranslateResult{}, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	payload, err := jsonBody(map[string]string{
		"q": text, "source": normalizeSource(source), "target": target,
		"format": "text", "api_key": c.apiKey,
	})
	if err != nil {
		return TranslateResult{}, errProviderBadResponse
	}
	var resp libreTranslateTranslateResp
	build := func(ctx context.Context) (*http.Request, error) {
		return newJSONRequest(ctx, http.MethodPost, c.baseURL+"/translate", payload)
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return TranslateResult{}, err
	}
	if strings.TrimSpace(resp.TranslatedText) == "" {
		return TranslateResult{}, errProviderBadResponse
	}
	result := TranslateResult{TranslatedText: resp.TranslatedText}
	if resp.DetectedLanguage != nil {
		result.DetectedLanguage = resp.DetectedLanguage.Language
		result.Confidence = resp.DetectedLanguage.Confidence
	}
	return result, nil
}

func (c *libreTranslateClient) Detect(ctx context.Context, text string) (DetectResult, error) {
	if c.baseURL == "" {
		return DetectResult{}, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	payload, err := jsonBody(map[string]string{"q": text, "api_key": c.apiKey})
	if err != nil {
		return DetectResult{}, errProviderBadResponse
	}
	var resp []libreTranslateDetection
	build := func(ctx context.Context) (*http.Request, error) {
		return newJSONRequest(ctx, http.MethodPost, c.baseURL+"/detect", payload)
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return DetectResult{}, err
	}
	if len(resp) == 0 {
		return DetectResult{}, errProviderBadResponse
	}
	best := resp[0]
	for _, d := range resp[1:] {
		if d.Confidence > best.Confidence {
			best = d
		}
	}
	return DetectResult{Language: best.Language, Confidence: best.Confidence}, nil
}

func (c *libreTranslateClient) Languages(ctx context.Context) ([]Language, error) {
	if c.baseURL == "" {
		return nil, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var resp []struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	languagesURL := c.baseURL + "/languages"
	if c.apiKey != "" {
		languagesURL += "?api_key=" + url.QueryEscape(c.apiKey)
	}
	build := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, languagesURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return nil, err
	}
	out := make([]Language, 0, len(resp))
	for _, l := range resp {
		out = append(out, Language{Code: l.Code, Name: l.Name})
	}
	return out, nil
}
