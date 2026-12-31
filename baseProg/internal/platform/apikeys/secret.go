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

// MinCustomerKeyLength is kept for callers that reference the old
// floor; the real manual-key gate is the random format below
// (LAW-BASEPROG-AUTH-05, A2-P1-02 round 4).
const MinCustomerKeyLength = 32

// manualKeyFormatHint is the operator-facing format contract. Every
// manual-key rejection carries it, so the error always names the
// required formats and server generation; it never carries the key.
const manualKeyFormatHint = "use server generation, or supply a manual key in a real random format: bp_ plus a base64url body of at least 43 characters decoding to at least 32 bytes, at least 64 hexadecimal characters, or an unprefixed base64url string of at least 43 characters decoding to at least 32 bytes"

func manualKeyError(reason string) error {
	return fmt.Errorf("apikeys: %s; %s", reason, manualKeyFormatHint)
}

// isWordPhrase detects a hyphen/underscore-separated lowercase word
// phrase (correct-horse-battery-staple-...) that happens to fit the
// base64url shape. A random base64url key essentially never has 4+
// all-lowercase-letter segments, so this cannot false-reject one.
func isWordPhrase(s string) bool {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	if len(parts) < 4 {
		return false
	}
	for _, part := range parts {
		if len(part) < 2 {
			return false
		}
		for _, r := range part {
			if r < 'a' || r > 'z' {
				return false
			}
		}
	}
	return true
}

// manualKeyRandomPart validates the round-4 random format
// (LAW-BASEPROG-AUTH-05, A2-P1-02) and returns the random part the
// pattern check runs on: the bp_ body, or the whole key for the hex
// and unprefixed base64url forms. Anything else — a short
// alphabetic key, a passphrase, a pattern in a non-random shape —
// is rejected by the format itself, without a pattern arms race.
func manualKeyRandomPart(key string) (string, bool) {
	if body, ok := strings.CutPrefix(key, "bp_"); ok {
		if base64URLDecodesTo(body, 43, 32) {
			return body, true
		}
		return "", false
	}
	if len(key) >= 64 && isHexString(key) {
		return key, true
	}
	if base64URLDecodesTo(key, 43, 32) {
		return key, true
	}
	return "", false
}

// base64URLDecodesTo reports whether s is base64url (raw or padded)
// with at least minChars data characters decoding to at least
// minBytes bytes. Standard-base64 '+' and '/' are not base64url.
func base64URLDecodesTo(s string, minChars, minBytes int) bool {
	data := strings.TrimRight(s, "=")
	if len(s)-len(data) > 2 || len(data) < minChars {
		return false
	}
	for _, r := range data {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' ||
			r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	decoded, err := base64.RawURLEncoding.DecodeString(data)
	return err == nil && len(decoded) >= minBytes
}

func isHexString(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return s != ""
}

// ValidateCustomerKey rejects a supplied customer key that is not in
// a real random format, or is predictable inside an allowed format
// (LAW-BASEPROG-AUTH-05, A2-P1-02 round 4). It gates only creating,
// rotating, or migrating to a new key; resolving an already-stored
// key never calls it, so existing keys keep working whatever their
// shape. Server generation is the default and always passes.
func ValidateCustomerKey(key string) error {
	if key != strings.TrimSpace(key) {
		return manualKeyError("api key must not have surrounding whitespace")
	}
	// A retired sample value is rejected in any shape (by hash).
	// Placeholder substrings are not checked here: the format gate
	// already rejects placeholder shapes, and a random allowed-
	// format key containing e.g. "todo" or "xxxx" by chance is not
	// weaker — substring markers false-rejected about 1 in 2000
	// generated bp_ keys (round 4 measurement).
	sum := sha256.Sum256([]byte(key))
	if retiredSampleKeyHashes[hex.EncodeToString(sum[:])] {
		return manualKeyError("api key is a retired sample value")
	}
	randomPart, ok := manualKeyRandomPart(key)
	if !ok {
		return manualKeyError("api key is not in an accepted random format")
	}
	lower := strings.ToLower(key)
	for _, weak := range []string{"password", "qwerty", "letmein", "admin123"} {
		if strings.Contains(lower, weak) {
			return manualKeyError("api key is a known weak pattern")
		}
	}
	if isWordPhrase(randomPart) {
		return manualKeyError("api key is a word phrase, not a random key")
	}
	runes := []rune(randomPart)
	freq := map[rune]int{}
	for _, r := range runes {
		freq[r]++
	}
	// Diversity: a base64url body needs at least 16 distinct
	// characters; a long hex-style key (56+) may have as few as 12
	// (random hex64 misses 3+ symbols about 0.25% of the time,
	// which is chance, not weakness; the pattern check below
	// carries the real gate).
	minDistinct := 16
	if len(runes) >= 56 {
		minDistinct = 12
	}
	if len(freq) < minDistinct {
		return manualKeyError("api key has too little entropy")
	}
	// Estimated entropy: Shannon entropy per character times
	// length. A random allowed-format key estimates far above
	// 128 bits; this only stops degenerate alphabets.
	var entropy float64
	for _, n := range freq {
		p := float64(n) / float64(len(runes))
		entropy -= p * math.Log2(p)
	}
	if entropy*float64(len(runes)) < 128 {
		return manualKeyError("api key has too little entropy")
	}
	if predictablePattern(runes) {
		return manualKeyError("api key is a predictable pattern")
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
//   - window: one step explaining all 7 transitions in any
//     8-character window, catching an exact walk segment inside a
//     longer key. (Round 4: 6 of 7 false-rejected random hex64
//     keys at about 0.15%; an exact segment is the obvious pattern
//     that must stay rejected inside an allowed format.)
//   - interleaved: splitting into 2..6 subsequences, the dominant
//     step of each subsequence together explaining >=65% of
//     intra-subsequence transitions (a1b2c3..., step cycles).
//   - step cycle: the transition sequence itself periodic with
//     period 1..12 explaining >=80% of transitions, catching a
//     repeating step cycle (1,2,...,7) and interleaved strands of
//     any stride up to 12 inside an allowed format.
//   - affine recurrence: x(i+1) = a*x(i)+b (mod alphabet) explaining
//     >=80% of transitions, catching modular multiplication.
//
// Random keys sit far below every threshold: a given step explains
// roughly 1/alphabet of transitions, so the false-reject rate for
// allowed-format keys is measured in tests with crypto/rand on at
// least 2000 samples per class and is effectively zero.
func predictablePattern(runes []rune) bool {
	n := len(runes)
	// Long same-character run. Eight or more: a run of 6 occurs by
	// chance in random hex64 keys (measured 3/20000 at threshold
	// 6, round 4) and is not weakness when the rest is random; a
	// full run key is caught by the period check and a run segment
	// of 8+ is the obvious pattern that stays rejected.
	run := 1
	for i := 1; i < n; i++ {
		if runes[i] == runes[i-1] {
			run++
			if run > 7 {
				return true
			}
		} else {
			run = 1
		}
	}
	// Periodic repetition: some period p <= n/2 explains most chars.
	// Early exit keeps a long supplied key from making this O(n^2).
	for p := 1; p <= n/2; p++ {
		match := 0
		need := int(0.6*float64(n-p)) + 1
		for i := p; i < n; i++ {
			if runes[i] == runes[i-p] {
				match++
			}
			if match+(n-1-i) < need {
				break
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
		// Any 8-char window that is exactly one fixed-step walk.
		for i := 0; i+8 <= len(vals); i++ {
			if dominantStepCount(vals[i:i+8], alpha.modulus) >= 7 {
				return true
			}
		}
		if stepCyclePattern(vals, alpha.modulus) || affinePattern(vals, alpha.modulus) {
			return true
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

// stepCyclePattern detects a periodic transition sequence: the step
// from each character to the next repeats with a small period
// (1..12), as in a 1,2,...,7 step cycle or interleaved fixed-step
// strands of any stride up to 12. Random transitions repeat a given
// step with probability about 1/alphabet, so >=80% agreement over at
// least 20 comparisons is effectively never chance.
func stepCyclePattern(vals []int, modulus int) bool {
	if modulus <= 0 || len(vals) < 24 {
		return false
	}
	diffs := make([]int, len(vals)-1)
	for i := 1; i < len(vals); i++ {
		d := (vals[i] - vals[i-1]) % modulus
		if d < 0 {
			d += modulus
		}
		diffs[i-1] = d
	}
	for period := 1; period <= 12 && period < len(diffs); period++ {
		match, total := 0, len(diffs)-period
		if total < 20 {
			continue
		}
		for i := period; i < len(diffs); i++ {
			if diffs[i] == diffs[i-period] {
				match++
			}
		}
		if float64(match)/float64(total) >= 0.8 {
			return true
		}
	}
	return false
}

// affinePattern detects x(i+1) = a*x(i)+b (mod alphabet) explaining
// at least 80% of transitions — modular multiplication (b=0) and
// linear congruential walks. Candidate (a,b) pairs are derived from
// the first transition and pruned on the next few, so the cost is
// trivial; a random key matches a given recurrence with probability
// about 1/alphabet per transition.
func affinePattern(vals []int, modulus int) bool {
	if modulus <= 0 || len(vals) < 24 {
		return false
	}
	total := len(vals) - 1
	for a := 0; a < modulus; a++ {
		b := ((vals[1]-a*vals[0])%modulus + modulus) % modulus
		match := 0
		for i := 1; i < len(vals); i++ {
			if (a*vals[i-1]+b)%modulus == vals[i] {
				match++
			} else if i <= 6 {
				break // prune: a real recurrence fits the head
			}
			if match+(total-i) < int(0.8*float64(total))+1 {
				break
			}
		}
		if float64(match)/float64(total) >= 0.8 {
			return true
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
	alphabetOf("0123456789abcdefghijklmnopqrstuvwxyz-", false),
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
