package apikeys

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// A2-P1-02 round 4: a manual key is accepted only in a real random
// format (bp_ + base64url body >=43 chars decoding to >=32 bytes,
// >=64 hex chars, or unprefixed base64url >=43 chars decoding to
// >=32 bytes). Short alphabetic keys, phrases and every pattern
// probe from rounds 2-3 are rejected by the format itself, and an
// obvious pattern inside an allowed format is still rejected.
func TestManualKeyRandomFormatGate(t *testing.T) {
	weak := []string{
		// Inspector probes, round 2.
		"acegikmoqsuwy13579bdfhjlnprtvxz0", // step 2
		"adgjmpsvy258behknqtwz147cfilorux", // step 3
		"a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6", // interleaved
		"13579bdfhjlnprtvxz02468acegikmoq", // odd then even
		// Inspector probes, round 3.
		"2j7pdv95masgyc8pdvj1fbsgym4ievj1p7lhym4sao",  // 7-strand interleaved step 3, 42 chars
		"0136aflstvy27dklnquz5cdfimrx457aejpwxz26bho", // step cycle 1..7, inside base64url format
		// Phrase and short alphabetic shapes.
		"correct-horse-battery-staple-sunshine",
		"correct-horse-battery-staple-sunshine-moonlight",
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE", // 32-char alnum, was accepted pre-round-4
		"vK8mQ2zR7pL4wN9tY3sD6fG1hJ5kM8nB4", // 34-char alnum
		// Obvious patterns inside an allowed format.
		strings.Repeat("0123456789abcdef", 4),                                                      // sequential hex 64
		"bp_" + walk("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", 0, 1, 43), // bp_ sequential body
		"bp_" + strings.Repeat("a1", 22),                                                           // bp_ periodic body
		strings.Repeat("0123456789abcdef", 4)[:63],                                                 // hex 63: too short
		"bp_" + "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP",                                          // bp_ body 42 chars
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP",                                                  // unprefixed 42 chars
	}
	// Modular multiplication x -> 5x (mod 37) over a 37-symbol
	// alphabet, both at probe length and inside the base64url
	// format length.
	alpha37 := "0123456789abcdefghijklmnopqrstuvwxyz-"
	mul := func(n int) string {
		x, out := 1, make([]byte, n)
		for i := range out {
			out[i] = alpha37[x]
			x = (x * 5) % 37
		}
		return string(out)
	}
	weak = append(weak, mul(32), mul(44))
	// Standard base64 (+ and /) is not base64url.
	weak = append(weak, "X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5eR8tY1uI4oP7aS9dF2gH5jK8lZ3xC6vB9nM0qW+RtY/")

	for _, k := range weak {
		err := ValidateCustomerKey(k)
		if err == nil {
			t.Errorf("weak/format-invalid key %q accepted", k)
			continue
		}
		if !strings.Contains(err.Error(), "server generation") ||
			!strings.Contains(err.Error(), "bp_") ||
			!strings.Contains(err.Error(), "64 hexadecimal") {
			t.Errorf("error for %q does not name required format and server generation: %v", k, err)
		}
		if strings.Contains(err.Error(), k) {
			t.Errorf("error leaks the supplied key: %v", err)
		}
	}

	strong := []string{
		"9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f", // hex 64
		"9F2C7A41B8E03D65F1A94C72E8B05D36A7F1C94E2B6085D3F7A1C9E4B25680D7F", // uppercase hex 64
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e",                      // base64url 43
		"bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e",                   // bp_ body 43
		"vK8mQ2zR7pL4wN9tY3sD6fG1hJ5kM8nB4cX7aS0dF3gH6jK9lP2qW5eR8tY1uI4o",  // base64url 60
	}
	for _, k := range strong {
		if err := ValidateCustomerKey(k); err != nil {
			t.Errorf("allowed-format key %q rejected: %v", k, err)
		}
	}
}

// A2-P1-02 round 4: false-reject rate measured with crypto/rand,
// 2000 samples of each allowed class. Goal is exactly 0; a sample
// rejected here means a threshold is wrong, not bad luck to hide.
func TestAllowedFormatFalseRejectCryptoRand(t *testing.T) {
	const perClass = 2000
	classes := []struct {
		name string
		gen  func() (string, error)
	}{
		{"bp_", func() (string, error) { return GenerateKey() }},
		{"base64url43", func() (string, error) {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				return "", err
			}
			return base64.RawURLEncoding.EncodeToString(b), nil
		}},
		{"hex64", func() (string, error) {
			b := make([]byte, 32)
			if _, err := rand.Read(b); err != nil {
				return "", err
			}
			return hex.EncodeToString(b), nil
		}},
	}
	for _, c := range classes {
		rejected := 0
		for i := 0; i < perClass; i++ {
			k, err := c.gen()
			if err != nil {
				t.Fatal(err)
			}
			if err := ValidateCustomerKey(k); err != nil {
				rejected++
				if rejected <= 3 {
					t.Logf("false reject %s: %v", c.name, err)
				}
			}
		}
		t.Logf("false rejects %s: %d/%d", c.name, rejected, perClass)
		if rejected != 0 {
			t.Errorf("false rejects %s: %d/%d, want 0", c.name, rejected, perClass)
		}
	}
}

// A2-P1-02 round 4: the format gate is only for new keys. An
// already-stored key with a non-format shape still resolves, while
// creating a new key with that shape is rejected.
func TestExistingStoredKeyResolvesDespiteFormat(t *testing.T) {
	rdb := newTestRedis(t)
	s := NewStore(rdb, map[string]string{"old-static-weak-key": "free"})
	ctx := context.Background()
	legacyShape := "old-stored-weak-key-123"
	if err := ValidateCustomerKey(legacyShape); err == nil {
		t.Fatal("test premise broken: legacy shape passes the new format gate")
	}
	if err := rdb.HSet(ctx, recordKey(legacyShape),
		"version", "2", "owner", "proj-a", "scopes", "news",
		"plan", "free", "quota_per_minute", "30", "enabled", "1",
		"status", "active", "created_at", "1700000000").Err(); err != nil {
		t.Fatal(err)
	}
	if err := rdb.SAdd(ctx, indexSetKey, HashID(legacyShape)).Err(); err != nil {
		t.Fatal(err)
	}
	id, ok := s.LookupIdentity(legacyShape)
	if !ok || id.Owner != "proj-a" {
		t.Fatalf("existing stored key did not resolve: %+v ok=%v", id, ok)
	}
	if _, ok := s.LookupIdentity("old-static-weak-key"); !ok {
		t.Fatal("existing static fallback key did not resolve")
	}
	if _, err := s.CreateV2(ctx, CreateInput{
		Key: legacyShape, Owner: "proj-a", Plan: "free", Scopes: []string{"news"}}); err == nil {
		t.Fatal("creating a new key with a non-format shape was accepted")
	}
}
