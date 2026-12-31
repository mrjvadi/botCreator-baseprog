package apikeys

import "testing"

// LAW-BASEPROG-AUTH-08: sample/placeholder/short bootstrap credentials
// are rejected; a long random-looking value passes. The retired sample
// values themselves are never written in tests or code (hash only).
func TestValidateBootstrapSecret(t *testing.T) {
	for _, weak := range []string{
		"",
		"short",
		"0123456789abcdef0123456789abcde",        // 31 chars
		"example-key-0123456789abcdef0123456789", // placeholder marker, long
		"sample-0123456789abcdef0123456789ab",
	} {
		if err := ValidateBootstrapSecret("API_KEYS", weak); err == nil {
			t.Fatalf("weak credential %q must be rejected", weak)
		}
	}
	if err := ValidateBootstrapSecret("API_KEYS", "0123456789abcdef0123456789abcdef"); err != nil {
		t.Fatalf("strong credential rejected: %v", err)
	}
}

func TestParseStaticKeys(t *testing.T) {
	if store, err := ParseStaticKeys(""); err != nil || len(store) != 0 {
		t.Fatalf("empty API_KEYS = %v, %v; want empty store, no error", store, err)
	}
	for _, raw := range []string{
		"short:pro",
		"0123456789abcdef0123456789abcdef:enterprise",
		"0123456789abcdef0123456789abcdef",
		":pro",
	} {
		if _, err := ParseStaticKeys(raw); err == nil {
			t.Fatalf("API_KEYS %q must be rejected", raw)
		}
	}
	store, err := ParseStaticKeys("0123456789abcdef0123456789abcdef:pro")
	if err != nil || len(store) != 1 {
		t.Fatalf("valid API_KEYS = %v, %v", store, err)
	}
}
