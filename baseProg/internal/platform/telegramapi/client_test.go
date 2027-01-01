package telegramapi

import (
	"strings"
	"testing"
)

func TestRedactAllForms(t *testing.T) {
	token := "123:ab cd+ef"
	s := token + " " + "123%3Aab%20cd%2Bef" + " " + "123%3Aab+cd%2Bef"
	out := Redact(s, token)
	if strings.Contains(out, "ab") {
		t.Fatalf("token leaked: %s", out)
	}
}

func TestValidBaseURL(t *testing.T) {
	for raw, want := range map[string]bool{
		"https://api.telegram.org": true,
		"http://botapi:8081":       true,
		"http://127.0.0.1:8081":    true,
		"http://evil.example.com":  false,
		"ftp://api.telegram.org":   false,
		"":                         false,
	} {
		if got := ValidBaseURL(raw); got != want {
			t.Errorf("ValidBaseURL(%q)=%v want %v", raw, got, want)
		}
	}
}
