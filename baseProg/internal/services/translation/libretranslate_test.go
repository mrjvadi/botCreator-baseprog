package translation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// libreTranslateFixture is a minimal fixture server implementing
// LibreTranslate's documented /translate, /detect, and /languages
// contract (https://libretranslate.com/docs). This is NOT a live
// LibreTranslate instance — see this package's doc comments and the
// executor's report for why (no unattended-testing-safe public instance
// exists) — it exists so this adapter's request/response mapping and
// error redaction can be verified without a real dependency.
func libreTranslateFixture(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/translate", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Q, Source, Target string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		resp := map[string]any{"translatedText": "[" + body.Target + "] " + body.Q}
		if body.Source == "auto" {
			resp["detectedLanguage"] = map[string]any{"confidence": 0.93, "language": "en"}
		}
		json.NewEncoder(w).Encode(resp)
	})
	mux.HandleFunc("/detect", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]any{{"confidence": 0.4, "language": "fr"}, {"confidence": 0.95, "language": "en"}})
	})
	mux.HandleFunc("/languages", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode([]map[string]string{{"code": "en", "name": "English"}, {"code": "fa", "name": "Persian"}})
	})
	return httptest.NewServer(mux)
}

func newTestLibreTranslateClient(baseURL string) *libreTranslateClient {
	return &libreTranslateClient{
		baseURL: baseURL,
		client:  &providerHTTPClient{http: http.DefaultClient, retries: 1, retryBase: time.Millisecond, name: "libretranslate"},
		timeout: 5 * time.Second,
	}
}

func TestLibreTranslateClientNotConfigured(t *testing.T) {
	c := newTestLibreTranslateClient("")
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

func TestLibreTranslateClientTranslate(t *testing.T) {
	srv := libreTranslateFixture(t)
	defer srv.Close()
	c := newTestLibreTranslateClient(srv.URL)

	result, err := c.Translate(t.Context(), "hello", "auto", "fa")
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}
	if result.TranslatedText != "[fa] hello" {
		t.Fatalf("TranslatedText = %q", result.TranslatedText)
	}
	if result.DetectedLanguage != "en" || result.Confidence != 0.93 {
		t.Fatalf("detection = %q/%v, want en/0.93", result.DetectedLanguage, result.Confidence)
	}
}

func TestLibreTranslateClientDetectPicksHighestConfidence(t *testing.T) {
	srv := libreTranslateFixture(t)
	defer srv.Close()
	c := newTestLibreTranslateClient(srv.URL)

	result, err := c.Detect(t.Context(), "hello")
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if result.Language != "en" || result.Confidence != 0.95 {
		t.Fatalf("Detect = %q/%v, want en/0.95", result.Language, result.Confidence)
	}
}

func TestLibreTranslateClientLanguages(t *testing.T) {
	srv := libreTranslateFixture(t)
	defer srv.Close()
	c := newTestLibreTranslateClient(srv.URL)

	langs, err := c.Languages(t.Context())
	if err != nil {
		t.Fatalf("Languages: %v", err)
	}
	if len(langs) != 2 || langs[0].Code != "en" {
		t.Fatalf("Languages = %+v", langs)
	}
}

func TestLibreTranslateClientErrorRedaction(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(secretMarker))
	}))
	defer srv.Close()
	c := newTestLibreTranslateClient(srv.URL)
	c.client.retries = 0

	_, err := c.Translate(t.Context(), secretMarker, "auto", "fa")
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), secretMarker) {
		t.Fatalf("error leaked text: %v", err)
	}
}
