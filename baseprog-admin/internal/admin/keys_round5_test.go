package admin

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A2-P1-02 round 5: the panel client rejects every manual key
// before any bus request, and the panel HTTP handlers reject a
// manual key/new_key with the explicit server-generated-only
// error (no record can be created through the panel either).
func TestPanelManualKeyForbidden(t *testing.T) {
	c := &Client{}
	manual := []string{
		"0123456789ab",
		"acegikmoqsuwy13579bdfhjlnprtvxz0",
		"Correct-Horse-Battery-Staple-Sunshine-Moonlight",
		"bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e",
	}
	for _, k := range manual {
		if _, _, err := c.CreateKey("op-1", "admin", KeyRequest{Key: k, Owner: "o", Plan: "free", Scopes: []string{"news"}}); !errors.Is(err, ErrManualKeyForbidden) {
			t.Fatalf("CreateKey manual err=%v", err)
		}
		if _, _, err := c.RotateKey("op-1", "admin", KeyRequest{KeyID: "x", NewKey: k}); !errors.Is(err, ErrManualKeyForbidden) {
			t.Fatalf("RotateKey manual err=%v", err)
		}
		if _, _, err := c.MigrateKey("op-1", "admin", KeyRequest{LegacyKey: "old", NewKey: k, Owner: "o", Plan: "free", Scopes: []string{"news"}}); !errors.Is(err, ErrManualKeyForbidden) {
			t.Fatalf("MigrateKey manual err=%v", err)
		}
	}

	// HTTP layer with a real session: manual values are rejected
	// before the (nil) bus client could ever be reached.
	a := testAuth()
	mux := NewMux(nil, NewHub(nil), NewHistory(), a)
	rec, body := login(t, a, testAdminKey)
	cookie := sessionCookie(t, rec)
	csrf, _ := body["csrf_token"].(string)
	for _, tc := range []struct{ path, payload string }{
		{"/api/keys", `{"key":"acegikmoqsuwy13579bdfhjlnprtvxz0","owner":"o","plan":"free","scopes":["news"]}`},
		{"/api/keys/rotate", `{"key_id":"x","new_key":"Correct-Horse-Battery-Staple-Sunshine-Moonlight"}`},
		{"/api/keys/migrate", `{"legacy_key":"old","new_key":"bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e","owner":"o","plan":"free","scopes":["news"],"legacy_until":1999999999}`},
	} {
		req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.payload))
		req.Host = "panel.example.test"
		req.AddCookie(cookie)
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("Origin", "https://panel.example.test")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusBadRequest ||
			!strings.Contains(w.Body.String(), "کلید فقط سروری تولید می‌شود") {
			t.Fatalf("%s manual = %d %s, want 400 explicit server-only error",
				tc.path, w.Code, w.Body.String())
		}
	}
}
