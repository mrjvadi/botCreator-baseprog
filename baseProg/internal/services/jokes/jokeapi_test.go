package jokes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Fixture responses below mirror JokeAPI v2's real shapes, verified
// empirically against https://v2.jokeapi.dev before writing this adapter
// (amount>=2 wraps in a "jokes" array; error responses are HTTP 400 with
// a well-formed {"error":true,...} body) — no live network call in the test.
const jokeAPIWrappedFixture = `{
  "error": false,
  "amount": 2,
  "jokes": [
    {"category":"Programming","type":"single","joke":"Fixture single-part joke.","flags":{"nsfw":false,"religious":false,"political":false,"racist":false,"sexist":false,"explicit":false},"id":1,"safe":true,"lang":"en"},
    {"category":"Pun","type":"twopart","setup":"Fixture setup.","delivery":"Fixture delivery.","flags":{"nsfw":false,"religious":false,"political":false,"racist":false,"sexist":false,"explicit":false},"id":2,"safe":true,"lang":"en"}
  ]
}`

const jokeAPIUnsafeFixture = `{
  "error": false,
  "amount": 1,
  "jokes": [
    {"category":"Dark","type":"single","joke":"Fixture unsafe placeholder, not real offensive content.","flags":{"nsfw":true,"religious":false,"political":false,"racist":false,"sexist":false,"explicit":true},"id":3,"safe":false,"lang":"en"}
  ]
}`

const jokeAPIErrorFixture = `{
  "error": true,
  "internalError": false,
  "code": 106,
  "message": "No matching joke found",
  "timestamp": 1787680024283
}`

func TestJokeAPIParsesWrappedShapeAndFieldsAllProvenance(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("lang"); got != "en" {
			t.Errorf("lang=%q", got)
		}
		if got := r.URL.Query().Get("amount"); got != "10" {
			t.Errorf("amount=%q", got)
		}
		w.Write([]byte(jokeAPIWrappedFixture))
	}))
	defer server.Close()

	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("FetchAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 jokes, got %d: %+v", len(got), got)
	}
	for _, j := range got {
		if j.Source != "jokeapi" || j.License == "" || j.Language != "en" || !j.Safe {
			t.Fatalf("unexpected joke: %+v", j)
		}
	}
}

func TestJokeAPIRequestsSafeModeWhenConfigured(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.URL.Query()["safe-mode"]; !ok {
			t.Error("expected safe-mode query parameter to be present")
		}
		w.Write([]byte(jokeAPIWrappedFixture))
	}))
	defer server.Close()

	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10, safeMode: true}
	if _, err := p.FetchAll(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestJokeAPIOmitsSafeModeWhenUnsafeAllowedAndPreservesUnsafeFlag(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := r.URL.Query()["safe-mode"]; ok {
			t.Error("did not expect safe-mode query parameter")
		}
		w.Write([]byte(jokeAPIUnsafeFixture))
	}))
	defer server.Close()

	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10, safeMode: false}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 joke, got %d", len(got))
	}
	for _, j := range got {
		if j.Safe {
			t.Fatalf("expected unsafe flag to be preserved from the API, got %+v", j)
		}
	}
}

func TestJokeAPISkipsUnsupportedLanguagesWithoutCallingRemote(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.Write([]byte(jokeAPIWrappedFixture))
	}))
	defer server.Close()

	// "fa" is not in JokeAPI's supported joke-language set (verified
	// empirically) — this is exactly why plan 009 requires a local
	// Persian corpus instead.
	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"fa"}, amount: 10}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 || called {
		t.Fatalf("expected fa to be skipped entirely, got %d jokes, called=%v", len(got), called)
	}
}

func TestJokeAPITreatsApplicationErrorAsEmptyNotFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		w.Write([]byte(jokeAPIErrorFixture))
	}))
	defer server.Close()

	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10}
	got, err := p.FetchAll(context.Background())
	if err != nil {
		t.Fatalf("application-level error should not be a fetch failure: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected no jokes from an error response, got %+v", got)
	}
}

func TestJokeAPIRejectsMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"broken"`))
	}))
	defer server.Close()

	p := &jokeAPIProvider{baseURL: server.URL, http: server.Client(), languages: []string{"en"}, amount: 10}
	if _, err := p.FetchAll(context.Background()); err == nil {
		t.Fatal("expected error for malformed JSON")
	}
}
