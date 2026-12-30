package translation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// googleTranslateFixture implements enough of Google Cloud Translation
// v2's documented REST contract
// (https://cloud.google.com/translate/docs/reference/rest/v2/translate) to
// exercise this adapter's request/response mapping. Not a live Google
// endpoint — no credentials are available in this environment; see this
// package's doc comments. Routes mirror googleTranslateBaseURL's shape
// (".../language/translate/v2", ".../v2/detect", ".../v2/languages") so
// the client's baseURL can simply be pointed at this server.
func googleTranslateFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/language/translate/v2/detect", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"detections": [][]map[string]any{{
			{"language": "fr", "confidence": 0.2}, {"language": "en", "confidence": 0.88},
		}}}})
	})
	mux.HandleFunc("/language/translate/v2/languages", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"languages": []map[string]string{{"language": "en", "name": "English"}}}})
	})
	mux.HandleFunc("/language/translate/v2", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"translations": []map[string]any{
			{"translatedText": "[" + r.Form.Get("target") + "] " + r.Form.Get("q"), "detectedSourceLanguage": "en"},
		}}})
	})
	return httptest.NewServer(mux)
}

func newTestGoogleClient(baseURL string) *googleTranslateClient {
	return &googleTranslateClient{
		apiKey:  "test-key-should-never-appear-in-any-error-or-log",
		baseURL: baseURL,
		client:  &providerHTTPClient{http: http.DefaultClient, retries: 0, retryBase: time.Millisecond, name: "google"},
		timeout: 5 * time.Second,
	}
}

func TestGoogleTranslateClientNotConfigured(t *testing.T) {
	c := &googleTranslateClient{client: &providerHTTPClient{http: http.DefaultClient, name: "google"}, timeout: time.Second}
	if _, err := c.Translate(t.Context(), "hi", "auto", "fa"); err != errProviderNotConfigured {
		t.Fatalf("Translate: err=%v, want errProviderNotConfigured", err)
	}
	if _, err := c.Detect(t.Context(), "hi"); err != errProviderNotConfigured {
		t.Fatalf("Detect: err=%v, want errProviderNotConfigured", err)
	}
	if _, err := c.Languages(t.Context()); err != errProviderNotConfigured {
		t.Fatalf("Languages: err=%v, want errProviderNotConfigured", err)
	}
}

func TestGoogleTranslateClientTranslate(t *testing.T) {
	srv := googleTranslateFixture(t)
	defer srv.Close()
	c := newTestGoogleClient(srv.URL + "/language/translate/v2")

	result, err := c.Translate(t.Context(), "hello", "auto", "fa")
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if result.TranslatedText != "[fa] hello" || result.DetectedLanguage != "en" {
		t.Fatalf("Translate result = %+v", result)
	}
}

func TestGoogleTranslateClientDetect(t *testing.T) {
	srv := googleTranslateFixture(t)
	defer srv.Close()
	c := newTestGoogleClient(srv.URL + "/language/translate/v2")

	result, err := c.Detect(t.Context(), "hello")
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if result.Language != "en" || result.Confidence != 0.88 {
		t.Fatalf("Detect = %+v, want en/0.88", result)
	}
}

func TestGoogleTranslateClientLanguages(t *testing.T) {
	srv := googleTranslateFixture(t)
	defer srv.Close()
	c := newTestGoogleClient(srv.URL + "/language/translate/v2")

	langs, err := c.Languages(t.Context())
	if err != nil {
		t.Fatalf("Languages: %v", err)
	}
	if len(langs) != 1 || langs[0].Code != "en" {
		t.Fatalf("Languages = %+v", langs)
	}
}

// TestGoogleTranslateRequestURLEmbedsKey documents that Google's
// documented v2 contract really does require the API key as a query
// parameter — which is exactly why providerHTTPClient.doJSON must never
// let http.Client.Do's *url.Error escape as-is (proven separately by
// TestProviderHTTPClientErrorNeverContainsRequestURL). This test only
// checks URL construction, not error redaction.
func TestGoogleTranslateRequestURLEmbedsKey(t *testing.T) {
	c := newTestGoogleClient("https://translation.googleapis.com/language/translate/v2")
	url := c.requestURL("/detect", nil)
	if !strings.Contains(url, "key=") || !strings.Contains(url, c.apiKey) {
		t.Fatalf("requestURL should embed the api key per Google's documented contract, got %q", url)
	}
}
