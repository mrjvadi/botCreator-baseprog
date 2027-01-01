package translation

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// googleTranslateBaseURL is Google Cloud Translation's stable v2 REST
// endpoint (https://cloud.google.com/translate/docs/reference/rest) — a
// constant, credential-free string, safe to reference anywhere (it is the
// per-request URL, built only inside each method below with the API key
// appended, that must never be logged).
const googleTranslateBaseURL = "https://translation.googleapis.com/language/translate/v2"

// googleTranslateClient is optional and requires an operator-provided
// GOOGLE_TRANSLATE_API_KEY — see the plan's privacy contract: this
// provider is never selected by default, only when TRANSLATION_PROVIDER=google
// and a key is explicitly configured, which is the "explicit
// data-processing decision" the plan requires before sending text to a
// third party. Not live-verified against Google's real API in this repo
// (no credentials available); implemented strictly against the documented
// v2 REST contract and covered by fixture tests.
type googleTranslateClient struct {
	apiKey  string
	baseURL string // googleTranslateBaseURL in production; overridden by tests to point at a fixture server
	client  *providerHTTPClient
	timeout time.Duration
}

func newGoogleTranslateClient(httpClient *http.Client, timeout time.Duration, retries int, baseURL, apiKey string) *googleTranslateClient {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = googleTranslateBaseURL
	}
	return &googleTranslateClient{
		apiKey:  apiKey,
		baseURL: validatedKnownHostBaseURL(baseURL, "translation.googleapis.com"),
		client:  &providerHTTPClient{http: httpClient, retries: retries, retryBase: 200 * time.Millisecond, name: "google"},
		timeout: timeout,
	}
}

func (c *googleTranslateClient) Name() string { return "google" }

type googleTranslateResp struct {
	Data struct {
		Translations []struct {
			TranslatedText         string `json:"translatedText"`
			DetectedSourceLanguage string `json:"detectedSourceLanguage"`
		} `json:"translations"`
	} `json:"data"`
}

// requestURL appends the API key as a query parameter, exactly as
// Google's v2 API requires. This URL is only ever handed to
// http.NewRequestWithContext inside a buildRequestFunc closure — it is
// never passed to log.Printf/fmt.Errorf/etc, and providerHTTPClient.doJSON
// deliberately discards http.Client.Do's error (which would otherwise wrap
// this exact URL, key included) rather than surfacing it.
func (c *googleTranslateClient) requestURL(path string, extra url.Values) string {
	if extra == nil {
		extra = url.Values{}
	}
	extra.Set("key", c.apiKey)
	return c.baseURL + path + "?" + extra.Encode()
}

func (c *googleTranslateClient) Translate(ctx context.Context, text, source, target string) (TranslateResult, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return TranslateResult{}, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	form := url.Values{}
	form.Set("q", text)
	form.Set("target", target)
	form.Set("format", "text")
	if src := normalizeSource(source); src != "auto" {
		form.Set("source", src)
	}
	body := form.Encode()
	var resp googleTranslateResp
	build := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.requestURL("", nil), strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return TranslateResult{}, err
	}
	if len(resp.Data.Translations) == 0 {
		return TranslateResult{}, errProviderBadResponse
	}
	t := resp.Data.Translations[0]
	if strings.TrimSpace(t.TranslatedText) == "" {
		return TranslateResult{}, errProviderBadResponse
	}
	return TranslateResult{TranslatedText: t.TranslatedText, DetectedLanguage: t.DetectedSourceLanguage}, nil
}

func (c *googleTranslateClient) Detect(ctx context.Context, text string) (DetectResult, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return DetectResult{}, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	form := url.Values{}
	form.Set("q", text)
	body := form.Encode()
	var resp struct {
		Data struct {
			Detections [][]struct {
				Language   string  `json:"language"`
				Confidence float64 `json:"confidence"`
			} `json:"detections"`
		} `json:"data"`
	}
	build := func(ctx context.Context) (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.requestURL("/detect", nil), strings.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return DetectResult{}, err
	}
	if len(resp.Data.Detections) == 0 || len(resp.Data.Detections[0]) == 0 {
		return DetectResult{}, errProviderBadResponse
	}
	best := resp.Data.Detections[0][0]
	for _, d := range resp.Data.Detections[0][1:] {
		if d.Confidence > best.Confidence {
			best = d
		}
	}
	return DetectResult{Language: best.Language, Confidence: best.Confidence}, nil
}

func (c *googleTranslateClient) Languages(ctx context.Context) ([]Language, error) {
	if c.apiKey == "" || c.baseURL == "" {
		return nil, errProviderNotConfigured
	}
	reqCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var resp struct {
		Data struct {
			Languages []struct {
				Language string `json:"language"`
				Name     string `json:"name"`
			} `json:"languages"`
		} `json:"data"`
	}
	build := func(ctx context.Context) (*http.Request, error) {
		extra := url.Values{"target": {"en"}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.requestURL("/languages", extra), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		return req, nil
	}
	if err := c.client.doJSON(reqCtx, build, &resp); err != nil {
		return nil, err
	}
	out := make([]Language, 0, len(resp.Data.Languages))
	for _, l := range resp.Data.Languages {
		out = append(out, Language{Code: l.Language, Name: l.Name})
	}
	return out, nil
}
