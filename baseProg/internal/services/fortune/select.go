package fortune

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"baseprog/internal/core"
)

// maxSeedLen bounds the client-provided anonymous seed for "daily". It's
// never persisted or logged — see ValidateSeed — so this is purely an
// abuse guard against absurdly large request bodies, not a privacy
// control in itself.
const maxSeedLen = 128

// RandomIndex returns a cryptographically unbiased index in [0, n) for
// the "hafez" (random) endpoint. crypto/rand.Int uses rejection sampling
// internally, so unlike `hash % n` or a non-cryptographic PRNG, every
// index in [0, n) is equally likely regardless of n (plans/010 step 3:
// "cryptographically unbiased random selection").
func RandomIndex(n int) (int, error) {
	if n <= 0 {
		return 0, errors.New("fortune: empty corpus")
	}
	idx, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0, fmt.Errorf("fortune: random index: %w", err)
	}
	return int(idx.Int64()), nil
}

// ValidateSeed trims a client-supplied anonymous seed for "daily" and
// rejects it only if it's unreasonably long. Empty is valid — see
// DailyIndex — it just means "today's fortune is the same for every
// anonymous caller" instead of varying per client. This never derives a
// seed from an API key or any authenticated identity, and never persists
// what's passed in (plans/010 step 3): the value only lives for the
// duration of this one call.
func ValidateSeed(raw string) (string, error) {
	seed := strings.TrimSpace(raw)
	if len(seed) > maxSeedLen {
		return "", fmt.Errorf("%w: seed must be at most %d characters", core.ErrBadRequest, maxSeedLen)
	}
	return seed, nil
}

// DailyIndex deterministically derives an index in [0, n) from a stable
// anonymous seed plus a calendar date string (see tehranDate) — the same
// (seed, date) pair always yields the same index, and it changes at
// Tehran local midnight since date is a plain calendar day. SHA-256
// (rather than a fast/insecure hash) makes it impractical for a caller
// to search for a seed that lands on a specific ghazal.
func DailyIndex(n int, seed, date string) (int, error) {
	if n <= 0 {
		return 0, errors.New("fortune: empty corpus")
	}
	sum := sha256.Sum256([]byte(date + "|" + seed))
	v := binary.BigEndian.Uint64(sum[:8])
	return int(v % uint64(n)), nil
}
