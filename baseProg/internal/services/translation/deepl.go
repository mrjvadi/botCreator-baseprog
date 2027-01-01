package translation

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// deepLClient is optional and requires an operator-provided DEEPL_API_KEY
// — same "explicit data-processing decision" reasoning as the Google
// adapter (see google.go). Credentials travel in the Authorization
// header, never the URL, which avoids the query-string leak risk the
// Google adapter has to defend against explicitly. Not live-verified
// against DeepL's real API in this repo (no credentials available);
// implemented strictly against the documented v2 REST contract
// (https://developers.deepl.com/docs) and covered by fixture tests.
type deepLClient struct {
	apiKey  string
	baseURL string
	client  *providerHTTPClient
	timeout time.Duration
}

func newDeepLClient(httpClient *http.Client, timeout time.Duration, retries int, baseURL, tier, apiKey string) *deepLClient {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api-free.deepl.com/v2"
		if strings.EqualFold(tier, "pro") {
			baseURL = "https://api.deepl.com/v2"
		}
	}
	return &deepLClient{
		apiKey:  apiKey,
		baseURL: validatedKnownHostBaseURL(baseURL, "api.deepl.com", "api-free.deepl.com"),
		client:  &providerHTTPClient{http: httpClient, retries: retries, retryBase: 200 * time.Millisecond, name: "deepl"},
		timeout: timeout,
	}
}

func (c *deepLClient) Name() string { return "deepl" }

type deeplTranslateResp struct {
	Translations []struct {
		DetectedSourceLanguage string `json:"detected_source_language"`
		Text                   string `json:"text"`
	} `json:"translations"`
}

func (c *deepLClient) authenticate(req *http.Request) {
	req.Header.Set("Authorization", "DeepL-Auth-Key "+c.apiKey)
}

func (c *deepLClient) Translate(ctx context.Context, text, source, target string) (TranslateResult, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return TranslateResult{}, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	form := url.Values{}
	form.Set("text", text)
	form.Set("target_lang", strings.ToUpper(target))
	if src := normalizeSource(source); src != "auto" {
		form.Set("source_lang", strings.ToUpper(src))
	}
	body := form.Encode()
	var resp deeplTranslateResp
	build := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/translate", strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		c.authenticate(req)
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return TranslateResult{}, err
	}
	if len(resp.Translations) == 0 {
		return TranslateResult{}, errProviderBadResponse
	}
	t := resp.Translations[0]
	if strings.TrimSpace(t.Text) == "" {
		return TranslateResult{}, errProviderBadResponse
	}
	return TranslateResult{TranslatedText: t.Text, DetectedLanguage: t.DetectedSourceLanguage}, nil
}

// Detect has no standalone DeepL endpoint — DeepL only reports a detected
// source language as a side effect of /translate. This pivots through a
// translation to a fixed, non-sensitive target language (EN) purely to
// read back detected_source_language; the translated text itself is
// discarded. DeepL's API does not return a detection confidence score, so
// Confidence is always 0 here — never fabricated.
func (c *deepLClient) Detect(ctx context.Context, text string) (DetectResult, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return DetectResult{}, errProviderNotConfigured
	}
	result, err := c.Translate(ctx, text, "auto", "EN")
	if err != nil {
		return DetectResult{}, err
	}
	if result.DetectedLanguage == "" {
		return DetectResult{}, errProviderBadResponse
	}
	return DetectResult{Language: result.DetectedLanguage}, nil
}

func (c *deepLClient) Languages(ctx context.Context) ([]Language, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return nil, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var resp []struct {
		Language string `json:"language"`
		Name     string `json:"name"`
	}
	build := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/languages?type=target", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		c.authenticate(req)
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return nil, err
	}
	out := make([]Language, 0, len(resp))
	for _, l := range resp {
		out = append(out, Language{Code: l.Language, Name: l.Name})
	}
	return out, nil
}
