package apikeys

import "testing"

// LAW-BASEPROG-AUTH-08: sample/placeholder/short bootstrap credentials
// are rejected; a long random-looking value passes. The retired sample
// values themselves are never written in tests or code (hash only).
func TestValidateBootstrapSecret(t *testing.T) {
	for _, weak := range []string{
		"",
		"short",
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aB",        // 31 chars
		"example-key-X9kQ2mZ7pL4vN8wR3tY6sD1fG5", // placeholder marker, long
		"sample-X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ",
	} {
		if err := ValidateBootstrapSecret("API_KEYS", weak); err == nil {
			t.Fatalf("weak credential %q must be rejected", weak)
		}
	}
	if err := ValidateBootstrapSecret("API_KEYS", "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc"); err != nil {
		t.Fatalf("strong credential rejected: %v", err)
	}
}

func TestParseStaticKeys(t *testing.T) {
	if store, err := ParseStaticKeys(""); err != nil || len(store) != 0 {
		t.Fatalf("empty API_KEYS = %v, %v; want empty store, no error", store, err)
	}
	for _, raw := range []string{
		"short:pro",
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc:enterprise",
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc",
		":pro",
	} {
		if _, err := ParseStaticKeys(raw); err == nil {
			t.Fatalf("API_KEYS %q must be rejected", raw)
		}
	}
	store, err := ParseStaticKeys("X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBc:pro")
	if err != nil || len(store) != 1 {
		t.Fatalf("valid API_KEYS = %v, %v", store, err)
	}
}
