package apikeys

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
)

// MinBootstrapSecretLength is the minimum length for bootstrap and
// operator credentials (LAW-BASEPROG-AUTH-08): the static legacy keys in
// API_KEYS and the shared admin/internal tokens. A copied example value
// or a short operator-chosen value must never become a real credential.
const MinBootstrapSecretLength = 32

// retiredSampleKeyHashes are SHA-256 hashes of the sample credential
// values that used to ship in the example env files (legacy gateway key
// and panel operator key). The values themselves are deliberately not
// stored anywhere in this repository; recognising them by hash lets
// startup and deploy reject them even if an old example file is copied.
var retiredSampleKeyHashes = map[string]bool{
	"e99cd6f9c57b85b112d134efdd0bdba9528cdace6a8613dde31aa2795a821594": true,
	"057ba03d6c44104863dc7361fe4578965d1887360f90a0895882e58a6248fc86": true,
}

var placeholderMarkers = []string{
	"example", "sample", "change-me", "placeholder",
	"replace", "your-", "your_", "todo", "xxxx",
}

// ValidateBootstrapSecret rejects an empty, retired-sample,
// placeholder-looking, or short bootstrap credential. name is the env
// var name used in the error; the value is never included in the error.
func ValidateBootstrapSecret(name, value string) error {
	v := strings.TrimSpace(value)
	if v == "" {
		return fmt.Errorf("%s is required and must not be empty", name)
	}
	sum := sha256.Sum256([]byte(v))
	if retiredSampleKeyHashes[hex.EncodeToString(sum[:])] {
		return fmt.Errorf("%s still holds a retired sample value; generate a fresh random credential", name)
	}
	lower := strings.ToLower(v)
	for _, marker := range placeholderMarkers {
		if strings.Contains(lower, marker) {
			return fmt.Errorf("%s looks like a placeholder; generate a fresh random credential", name)
		}
	}
	if len(v) < MinBootstrapSecretLength {
		return fmt.Errorf("%s is too short: bootstrap credentials need at least %d characters", name, MinBootstrapSecretLength)
	}
	return nil
}

// ParseStaticKeys parses API_KEYS="key1:plan1,key2:plan2" and validates
// every key as a bootstrap credential (LAW-BASEPROG-AUTH-08) and every
// plan against the catalogue. An empty value yields an empty store (no
// legacy keys configured is valid once migration is done); a malformed
// or weak entry is an error, never silently skipped, so a copied sample
// aborts startup instead of minting a full-scope legacy key.
func ParseStaticKeys(raw string) (map[string]string, error) {
	store := make(map[string]string)
	for pair := range strings.SplitSeq(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		k, plan, ok := strings.Cut(pair, ":")
		k = strings.TrimSpace(k)
		plan = strings.TrimSpace(plan)
		if !ok || k == "" || plan == "" {
			return nil, fmt.Errorf("API_KEYS entry is malformed: expected key:plan")
		}
		if err := ValidateBootstrapSecret("API_KEYS", k); err != nil {
			return nil, err
		}
		if _, valid := ValidPlan(plan); !valid {
			return nil, fmt.Errorf("API_KEYS entry has unknown plan %q", plan)
		}
		store[k] = plan
	}
	return store, nil
}

// MinCustomerKeyLength is the minimum length for a customer API key
// (LAW-BASEPROG-AUTH-05, A2-P1-02). Keys are stored only as SHA-256
// hashes, so a short operator-chosen key would be brute-forceable
// from its hash; the strength gate keeps low-entropy keys out.
const MinCustomerKeyLength = 32

// ValidateCustomerKey rejects a weak supplied customer key
// (LAW-BASEPROG-AUTH-05, A2-P1-02 round 2): too short, a retired
// sample or placeholder, whitespace/control characters, or
// predictable despite length and distinct characters. Length and
// distinct-count alone accepted a fully sequential key, so the gate
// also estimates Shannon entropy and rejects sequential/keyboard
// walks, periodic repetition, repeated substrings and long runs.
// Server-generated bp_ keys and reasonable random keys pass.
func ValidateCustomerKey(key string) error {
	if err := ValidateBootstrapSecret("api key", key); err != nil {
		return err
	}
	if key != strings.TrimSpace(key) {
		return fmt.Errorf("api key must not have surrounding whitespace")
	}
	lower := strings.ToLower(key)
	for _, weak := range []string{"password", "qwerty", "letmein", "admin123"} {
		if strings.Contains(lower, weak) {
			return fmt.Errorf("api key is a known weak pattern: generate a fresh random key")
		}
	}
	runes := []rune(key)
	freq := map[rune]int{}
	for _, r := range runes {
		if r <= ' ' || r == 0x7f {
			return fmt.Errorf("api key must not contain whitespace or control characters")
		}
		freq[r]++
	}
	// Diversity: a 32-char key needs at least 16 distinct characters;
	// a long hex-style key (56+) may have as few as 14.
	minDistinct := 16
	if len(runes) >= 56 {
		minDistinct = 14
	}
	if len(freq) < minDistinct {
		return fmt.Errorf("api key has too little entropy: generate a fresh random key")
	}
	// Estimated entropy: Shannon entropy per character times length.
	// A sequential 12-symbol key estimates about 112 bits and fails;
	// a generated bp_ key estimates well above 180.
	var entropy float64
	for _, n := range freq {
		p := float64(n) / float64(len(runes))
		entropy -= p * math.Log2(p)
	}
	if entropy*float64(len(runes)) < 128 {
		return fmt.Errorf("api key has too little entropy: generate a fresh random key")
	}
	if predictablePattern(runes) {
		return fmt.Errorf("api key is a predictable pattern: generate a fresh random key")
	}
	return nil
}

// predictablePattern detects sequential walks (0123..., abcd...,
// including across the digit/letter boundary), keyboard walks,
// periodic repetition (a short block repeated), repeated trigrams
// and long same-character runs.
func predictablePattern(runes []rune) bool {
	n := len(runes)
	// Long same-character run.
	run := 1
	for i := 1; i < n; i++ {
		if runes[i] == runes[i-1] {
			run++
			if run > 3 {
				return true
			}
		} else {
			run = 1
		}
	}
	// Periodic repetition: some period p <= n/2 explains most chars.
	for p := 1; p <= n/2; p++ {
		match := 0
		for i := p; i < n; i++ {
			if runes[i] == runes[i-p] {
				match++
			}
		}
		if float64(match)/float64(n-p) >= 0.7 {
			return true
		}
	}
	// Sequential / keyboard adjacency ratio.
	seq := "0123456789abcdefghijklmnopqrstuvwxyz"
	rows := []string{"qwertyuiop", "asdfghjkl", "zxcvbnm", "0123456789"}
	pos := func(r rune) int {
		return strings.IndexRune(seq, lowerRune(r))
	}
	adjacent := 0
	for i := 1; i < n; i++ {
		a, b := pos(runes[i-1]), pos(runes[i])
		if a >= 0 && b >= 0 && (b-a == 1 || a-b == 1) {
			adjacent++
			continue
		}
		for _, row := range rows {
			ia := strings.IndexRune(row, lowerRune(runes[i-1]))
			ib := strings.IndexRune(row, lowerRune(runes[i]))
			if ia >= 0 && ib >= 0 && (ib-ia == 1 || ia-ib == 1) {
				adjacent++
				break
			}
		}
	}
	if n > 1 && float64(adjacent)/float64(n-1) >= 0.35 {
		return true
	}
	// Repeated trigrams: random keys almost never repeat one.
	if n >= 12 {
		seen := map[string]bool{}
		total := n - 2
		for i := 0; i+2 < n; i++ {
			seen[string(runes[i:i+3])] = true
		}
		if float64(len(seen))/float64(total) < 0.6 {
			return true
		}
	}
	return false
}

func lowerRune(r rune) rune {
	if r >= 'A' && r <= 'Z' {
		return r + ('a' - 'A')
	}
	return r
}

// GenerateKey mints a fresh customer key from cryptographic
// randomness (256 bits, bp_ prefix). The value is delivered to the
// operator exactly once and never stored or logged (AUTH-05).
func GenerateKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "bp_" + base64.RawURLEncoding.EncodeToString(b), nil
}
