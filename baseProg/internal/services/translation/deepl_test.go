package translation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// deepLFixture implements enough of DeepL's documented v2 REST contract
// (https://developers.deepl.com/docs/api-reference/translate) to exercise
// this adapter. Not a live DeepL endpoint — no credentials are available
// in this environment; see this package's doc comments. It also asserts
// the Authorization header is present and never logs it.
func deepLFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/translate", func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "DeepL-Auth-Key ") {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		r.ParseForm()
		json.NewEncoder(w).Encode(map[string]any{"translations": []map[string]any{
			{"text": "[" + r.Form.Get("target_lang") + "] " + r.Form.Get("text"), "detected_source_language": "EN"},
		}})
	})
	mux.HandleFunc("/languages", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]string{{"language": "EN", "name": "English"}, {"language": "FA", "name": "Persian"}})
	})
	return httptest.NewServer(mux)
}

func newTestDeepLClient(baseURL string) *deepLClient {
	return &deepLClient{
		apiKey:  "test-deepl-key-should-never-appear-in-logs",
		baseURL: baseURL,
		client:  &providerHTTPClient{http: http.DefaultClient, retries: 0, retryBase: time.Millisecond, name: "deepl"},
		timeout: 5 * time.Second,
	}
}

func TestDeepLClientNotConfigured(t *testing.T) {
	c := &deepLClient{client: &providerHTTPClient{http: http.DefaultClient, name: "deepl"}, timeout: time.Second}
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

func TestDeepLClientTranslate(t *testing.T) {
	srv := deepLFixture(t)
	defer srv.Close()
	c := newTestDeepLClient(srv.URL)

	result, err := c.Translate(t.Context(), "hello", "auto", "fa")
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if result.TranslatedText != "[FA] hello" || result.DetectedLanguage != "EN" {
		t.Fatalf("Translate result = %+v", result)
	}
}

func TestDeepLClientDetectPivotsThroughTranslate(t *testing.T) {
	srv := deepLFixture(t)
	defer srv.Close()
	c := newTestDeepLClient(srv.URL)

	result, err := c.Detect(t.Context(), "hello")
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if result.Language != "EN" {
		t.Fatalf("Detect = %+v, want EN", result)
	}
	if result.Confidence != 0 {
		t.Fatalf("Detect confidence = %v, want 0 (DeepL never reports one — must not be fabricated)", result.Confidence)
	}
}

func TestDeepLClientLanguages(t *testing.T) {
	srv := deepLFixture(t)
	defer srv.Close()
	c := newTestDeepLClient(srv.URL)

	langs, err := c.Languages(t.Context())
	if err != nil {
		t.Fatalf("Languages: %v", err)
	}
	if len(langs) != 2 {
		t.Fatalf("Languages = %+v", langs)
	}
}
