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

// Checkpoint 92 C-1: lowercase and mixed percent forms are masked.
func TestRedactLowercasePercentForms(t *testing.T) {
	token := "123:ab-cd_ef+gh/ij"
	forms := []string{
		"123%3aab%2dcd%5fef%2bgh%2fij",
		"123%3Aab%2Dcd%5Fef%2Bgh%2Fij",
		"123%3aab-cd_ef+gh/ij",
		"%31%32%33%3aab%2dcd%5fef%2bgh%2fij",
		token,
	}
	for _, f := range forms {
		out := Redact("url /bot"+f+"/sendMessage end", token)
		if strings.Contains(out, "ab") || strings.Contains(out, "%3") || strings.Contains(out, "123") {
			t.Fatalf("form %q leaked: %s", f, out)
		}
	}
}
