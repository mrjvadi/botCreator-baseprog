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
// (LAW-BASEPROG-AUTH-05, A2-P1-02 rounds 2-3): too short, a retired
// sample or placeholder, whitespace/control characters, or
// predictable despite length and distinct characters. Shannon
// entropy alone accepted fixed-step and interleaved walks with many
// distinct characters, so the gate also rejects any fixed-step walk
// (any step size, either direction), interleaved/odd-even
// subsequence walks, block-swapped walks, keyboard walks, periodic
// repetition, repeated substrings and long runs. A detected pattern
// is never overridden by the entropy estimate. Server-generated bp_
// keys and reasonable random keys pass.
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
	// a long hex-style key (56+) may have as few as 12 (random hex64
	// misses 3+ symbols about 0.25% of the time, which is chance,
	// not weakness; pattern checks below carry the real gate).
	minDistinct := 16
	if len(runes) >= 56 {
		minDistinct = 12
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

// predictablePattern detects walks and repetitions that make a key
// guessable however many distinct characters it has (A2-P1-02
// round 3). Step-1 adjacency alone accepted step-2/step-3 walks,
// interleaved a1b2c3... and odd-then-even blocks, all with a Shannon
// estimate above 128 bits, so detection is by dominant fixed step:
//
//   - overall: one step (modulo the alphabet, so wrap-around counts
//     as the same step) explaining >=35% of transitions, in any of
//     several alphabets (0-9a-z, letters, digits, hex, keyboard
//     order, base64) or raw codepoints. This catches fixed-step
//     walks of any size/direction/start, odd/even blocks and
//     block-swapped walks (the step survives the swap).
//   - window: one step explaining >=6 of 7 transitions in any
//     8-character window, catching a walk segment inside a longer
//     key or blocks with different steps.
//   - interleaved: splitting into 2..6 subsequences, the dominant
//     step of each subsequence together explaining >=65% of
//     intra-subsequence transitions (a1b2c3..., step cycles).
//
// Random keys sit far below every threshold: a given step explains
// roughly 1/alphabet of transitions, so the false-reject rate for
// generated keys is measured in tests and is effectively zero.
func predictablePattern(runes []rune) bool {
	n := len(runes)
	// Long same-character run. Six or more: a run of 4-5 occurs by
	// chance in random hex keys (~1.5% at 4) and is not weakness
	// when the rest is random; a full run key is caught by the
	// period check above and a run segment by the window check.
	run := 1
	for i := 1; i < n; i++ {
		if runes[i] == runes[i-1] {
			run++
			if run > 5 {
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
		if float64(match)/float64(n-p) >= 0.6 {
			return true
		}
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
	// A repeated 8-character block anywhere (block swap/reuse).
	if n >= 16 {
		seen := map[string]bool{}
		for i := 0; i+8 <= n; i++ {
			block := string(runes[i : i+8])
			if seen[block] {
				return true
			}
			seen[block] = true
		}
	}
	for _, alpha := range keyAlphabets {
		vals := make([]int, 0, n)
		for _, r := range runes {
			if v, ok := alpha.pos(r); ok {
				vals = append(vals, v)
			}
		}
		// At least 80% coverage: compressing out the other
		// characters (digits only from a hex key, letters only)
		// manufactures accidental walks that are not in the key.
		if len(vals) < 20 || float64(len(vals)) < 0.8*float64(n) {
			continue
		}
		if dominantStep(vals, alpha.modulus) >= 0.35 {
			return true
		}
		// Any 8-char window that is (almost) one fixed-step walk.
		for i := 0; i+8 <= len(vals); i++ {
			if dominantStepCount(vals[i:i+8], alpha.modulus) >= 6 {
				return true
			}
		}
		// Interleaved subsequences, each with its own fixed step.
		for stride := 2; stride <= 6; stride++ {
			explained, total := 0, 0
			for off := 0; off < stride; off++ {
				var sub []int
				for i := off; i < len(vals); i += stride {
					sub = append(sub, vals[i])
				}
				if len(sub) < 4 {
					continue
				}
				explained += dominantStepCount(sub, alpha.modulus)
				total += len(sub) - 1
			}
			if total >= 12 && float64(explained)/float64(total) >= 0.65 {
				return true
			}
		}
	}
	return false
}

// keyAlphabet maps runes to positions in one ordering a walk could
// follow. modulus 0 means raw signed differences (codepoints).
type keyAlphabet struct {
	pos     func(rune) (int, bool)
	modulus int
}

func alphabetOf(order string, foldCase bool) keyAlphabet {
	positions := map[rune]int{}
	for i, r := range []rune(order) {
		positions[r] = i
	}
	return keyAlphabet{modulus: len(positions), pos: func(r rune) (int, bool) {
		if foldCase {
			r = lowerRune(r)
		}
		i, ok := positions[r]
		return i, ok
	}}
}

var keyAlphabets = []keyAlphabet{
	alphabetOf("0123456789abcdefghijklmnopqrstuvwxyz", true),
	alphabetOf("abcdefghijklmnopqrstuvwxyz", true),
	alphabetOf("0123456789", false),
	alphabetOf("0123456789abcdef", true),
	alphabetOf("1234567890qwertyuiopasdfghjklzxcvbnm", true),
	{modulus: 64, pos: func(r rune) (int, bool) {
		switch {
		case r >= 'A' && r <= 'Z':
			return int(r - 'A'), true
		case r >= 'a' && r <= 'z':
			return int(r-'a') + 26, true
		case r >= '0' && r <= '9':
			return int(r-'0') + 52, true
		case r == '+' || r == '-':
			return 62, true
		case r == '/' || r == '_':
			return 63, true
		}
		return 0, false
	}},
	{modulus: 0, pos: func(r rune) (int, bool) { return int(r), true }},
}

// dominantStepCount is how many transitions the single most common
// step explains; with a modulus, wrap-around is the same step.
func dominantStepCount(vals []int, modulus int) int {
	if len(vals) < 2 {
		return 0
	}
	counts := map[int]int{}
	best := 0
	for i := 1; i < len(vals); i++ {
		d := vals[i] - vals[i-1]
		if modulus > 0 {
			d = ((d % modulus) + modulus) % modulus
		}
		counts[d]++
		if counts[d] > best {
			best = counts[d]
		}
	}
	return best
}

func dominantStep(vals []int, modulus int) float64 {
	if len(vals) < 2 {
		return 0
	}
	return float64(dominantStepCount(vals, modulus)) / float64(len(vals)-1)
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
