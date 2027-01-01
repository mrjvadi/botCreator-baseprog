package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/platform/traffic"
)

// captureLog redirects the standard logger's output for the duration of a
// test and returns a function that yields everything written to it.
func captureLog(t *testing.T) func() string {
	t.Helper()
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(prev) })
	return func() string { return buf.String() }
}

// This is the plan's central requirement (plans/013-translation-service.md,
// "Sources and privacy contract" / "Verification and tests"): no request
// text, translated text, or API key may ever appear in logs, returned
// errors, or published events. Every test below plants a distinctive
// marker as "sensitive" text or a credential and asserts it never surfaces
// anywhere observable.

const sensitiveText = "MEDICAL-RECORD-patient-name-Zahra-diagnosis-XYZ-42"
const sensitiveKey = "sk-live-CREDENTIAL-must-never-leak-99887766"

func assertNoLeak(t *testing.T, label, haystack string, secrets ...string) {
	t.Helper()
	for _, secret := range secrets {
		if strings.Contains(haystack, secret) {
			t.Fatalf("%s leaked a secret (%q found in): %s", label, secret, haystack)
		}
	}
}

// TestNoLeakageOnProviderFailure drives a real HTTP round trip (fixture
// LibreTranslate server that fails and echoes something sensitive-shaped
// in its response body) through the full Service.translate path and
// checks stdlib logs, the returned JSON error body, and the Go error
// value itself.
func TestNoLeakageOnProviderFailure(t *testing.T) {
	getLog := captureLog(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := readAll(r.Body)
		if !strings.Contains(string(body), sensitiveText) {
			t.Errorf("fixture did not receive the expected sensitive text in the request — test is not exercising the leak path")
		}
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"` + sensitiveText + ` and key ` + sensitiveKey + `"}`))
	}))
	defer srv.Close()

	svc := testService(newTestLibreTranslateClient(srv.URL))
	svc.provider.(*libreTranslateClient).client.retries = 0

	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	out, err := svc.translate(context.Background(), reqBody)
	if err == nil {
		t.Fatal("expected an error from the failing provider")
	}
	assertNoLeak(t, "returned error", err.Error(), sensitiveText, sensitiveKey)
	assertNoLeak(t, "response body", string(out), sensitiveText, sensitiveKey)
	assertNoLeak(t, "stdlib log output", getLog(), sensitiveText, sensitiveKey)
}

// TestNoLeakageOnProviderSuccess covers the success path: translated text
// obviously appears in the JSON *response* (that's the point of the
// endpoint), but must never appear in logs or in the request ID.
func TestNoLeakageOnProviderSuccess(t *testing.T) {
	getLog := captureLog(t)

	svc := testService(&fakeProvider{})
	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	out, err := svc.translate(context.Background(), reqBody)
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	var resp TranslateResponse
	json.Unmarshal(out, &resp)
	if strings.Contains(resp.RequestID, sensitiveText) {
		t.Fatalf("request id derived from/contains request text: %q", resp.RequestID)
	}
	assertNoLeak(t, "stdlib log output", getLog(), sensitiveText, sensitiveKey)
}

// TestNoLeakageWhenProviderNotConfigured checks the "operator forgot to
// set an endpoint" path, which must fail closed with a generic error, not
// echo any part of the request.
func TestNoLeakageWhenProviderNotConfigured(t *testing.T) {
	getLog := captureLog(t)
	svc := testService(newTestLibreTranslateClient("")) // no endpoint configured

	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	_, err := svc.translate(context.Background(), reqBody)
	if err == nil {
		t.Fatal("expected an error when no provider endpoint is configured")
	}
	assertNoLeak(t, "returned error", err.Error(), sensitiveText, sensitiveKey)
	assertNoLeak(t, "stdlib log output", getLog(), sensitiveText, sensitiveKey)
}

// TestNoLeakageInRedisCache verifies the opt-in cache stores only a
// SHA-256 hash as the key and a JSON blob as the value that (for this
// specific plaintext, deliberately hard to "coincidentally" contain) does
// not literally embed the source text under the source-text field name in
// a way distinguishable from the translated text — concretely: the raw
// Redis key must never be (or contain) the plaintext, only its hash.
func TestNoLeakageInRedisCache(t *testing.T) {
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("miniredis: %v", err)
	}
	defer mr.Close()
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()

	svc := testService(&fakeProvider{})
	svc.cache = rdb
	svc.cacheSecret = []byte("test-cache-secret-at-least-32-chars!!")
	svc.cacheTTL = time.Minute

	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	ctx := traffic.WithOwner(context.Background(), "project-a", "key-1")
	if _, err := svc.translate(ctx, reqBody); err != nil {
		t.Fatalf("translate: %v", err)
	}

	keys := mr.Keys()
	if len(keys) == 0 {
		t.Fatal("expected the cache to have written a key")
	}
	for _, k := range keys {
		if strings.Contains(k, sensitiveText) {
			t.Fatalf("redis cache key contains plaintext: %q", k)
		}
		want := cacheKey(svc.cacheSecret, "project-a", "key-1", sensitiveText, "auto", "fa", "fake")
		if k != want {
			t.Fatalf("cache key %q does not match expected HMAC per-caller key %q", k, want)
		}
	}
}

// TestNoLeakageOnCancellationAndBadInput exercises the validation-error
// paths (which never touch a provider) and confirms they too never echo
// the offending text.
func TestNoLeakageOnCancellationAndBadInput(t *testing.T) {
	getLog := captureLog(t)
	svc := testService(&fakeProvider{})
	svc.maxInputBytes = 4 // force a size-limit rejection

	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	_, err := svc.translate(context.Background(), reqBody)
	if err == nil {
		t.Fatal("expected a size-limit error")
	}
	assertNoLeak(t, "returned error", err.Error(), sensitiveText)
	assertNoLeak(t, "stdlib log output", getLog(), sensitiveText)
}

// TestConfigNeverPublishesEvents documents and enforces that this service
// never calls its Publisher — the plan requires "publish no text events"
// by default, and the simplest way to guarantee that is to never call it
// at all. A Publisher that fails the test if invoked backs that up.
func TestConfigNeverPublishesEvents(t *testing.T) {
	called := false
	publish := Publisher(func(subject string, data []byte) error { called = true; return nil })
	svc := New(Config{Publish: publish})

	reqBody, _ := json.Marshal(TranslateRequest{Text: sensitiveText, Target: "fa"})
	svc.translate(context.Background(), reqBody) // error is fine/expected (no provider configured by default)
	svc.detect(context.Background(), []byte(`{"text":"hi"}`))

	if called {
		t.Fatal("translation service must never call Publish (no text events, per the plan)")
	}
}

func readAll(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		if err != nil {
			if err.Error() == "EOF" {
				return buf.Bytes(), nil
			}
			return buf.Bytes(), err
		}
	}
}
