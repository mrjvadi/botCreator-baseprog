package apikeys

import (
	"math/rand"
	"strings"
	"testing"
)

// walk builds a fixed-step walk over alphabet (modulo wrap), the
// shape an operator guessing a "strong-looking" key would produce.
func walk(alphabet string, start, step, n int) string {
	runes := []rune(alphabet)
	out := make([]rune, n)
	for i := range out {
		idx := ((start+i*step)%len(runes) + len(runes)) % len(runes)
		out[i] = runes[idx]
	}
	return string(out)
}

// A2-P1-02 round 3: the inspector's 4 fixed-step/interleaved probes
// and nearby variants (negative step, different start, block swap,
// other step sizes, keyboard/base64 walks, step cycles) are all
// rejected however many distinct characters they have.
func TestFixedStepAndInterleavedKeyRejected(t *testing.T) {
	seq := "0123456789abcdefghijklmnopqrstuvwxyz"
	weak := []string{
		// Inspector probes, round 2 REJECT.
		"acegikmoqsuwy13579bdfhjlnprtvxz0", // step 2
		"adgjmpsvy258behknqtwz147cfilorux", // step 3
		"a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6", // interleaved
		"13579bdfhjlnprtvxz02468acegikmoq", // odd then even
		// Nearby variants.
		"79bdfhjlnprtvxz0acegikmoqsuwy135", // block-swapped step 2
		"02468acegikmoqsuwy13579bdfhjlnpr", // even then odd
		"ACEGIKMOQSUWY13579BDFHJLNPRTVXZ0", // uppercase step 2
		"1a2b3c4d5e6f7g8h9i0j1k2l3m4n5o6",  // interleaved, digit first
		walk(seq, 10, -2, 32),              // negative step 2
		walk(seq, 35, -3, 32),              // negative step 3, other start
		walk(seq, 11, 2, 32),               // step 2, different start
		walk(seq, 3, 5, 32),                // step 5
		walk(seq, 7, 7, 40),                // step 7, longer
		walk(seq, 0, 11, 32),               // step 11
		walk("abcdefghijklmnopqrstuvwxyz", 0, 2, 32),
		walk("0123456789abcdef", 0, 3, 64),                      // hex step 3
		walk("1234567890qwertyuiopasdfghjklzxcvbnm", 10, 2, 32), // keyboard step 2
		walk("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", 0, 3, 43),
	}
	// Interleaved subsequences with different steps per strand.
	var inter strings.Builder
	for i := 0; i < 16; i++ {
		inter.WriteByte(byte('a' + (2*i)%26))
		inter.WriteByte(byte('0' + (3*i)%10))
	}
	weak = append(weak, inter.String())
	// Symbol-interleaved walk a!b!c!...
	var sym strings.Builder
	for i := 0; i < 16; i++ {
		sym.WriteByte(byte('a' + i))
		sym.WriteByte('!')
	}
	weak = append(weak, sym.String())
	// Step cycle +1+2+3+4 repeating over seq36.
	var cyc strings.Builder
	pos := 10
	steps := []int{1, 2, 3, 4}
	for i := 0; i < 32; i++ {
		cyc.WriteByte(seq[pos%36])
		pos += steps[i%4]
	}
	weak = append(weak, cyc.String())
	// Walk segment inside an otherwise strong-looking key, and a
	// repeated 8-char block in swapped order.
	weak = append(weak, "X9kQ2mZ7pL4vN8wRE7uI9oP2qW5eR8tY1uI4oP7aS9dF"+"abcdefghijklmnop")
	weak = append(weak, "X9kQ2mZ7E7uI9oP2qW5eR8tY1uI4oP7aS9dF2gH5jK8l"+"pL4vN8wR"+"X9kQ2mZ7E7uI9oP2qW5eR8tY1uI4oP7aS9dF2gH5jK8l"+"tY6sD1fG")

	for _, k := range weak {
		if err := ValidateCustomerKey(k); err == nil {
			t.Errorf("predictable key %q accepted", k)
		}
	}
}

// A2-P1-02 round 3: generated bp_ keys (20), a reasonable strong
// key and random-looking hex still pass, and the false-reject rate
// on a large deterministic random sample is measured, not assumed.
func TestRandomKeyFalseRejectRate(t *testing.T) {
	for i := 0; i < 20; i++ {
		k, err := GenerateKey()
		if err != nil || !strings.HasPrefix(k, "bp_") || ValidateCustomerKey(k) != nil {
			t.Fatalf("generated key %q err=%v rejected by gate", k, err)
		}
	}
	for _, k := range []string{
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcEE7uI9oP2qW5",
		"9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f",
	} {
		if err := ValidateCustomerKey(k); err != nil {
			t.Errorf("strong key rejected: %v", err)
		}
	}
	rng := rand.New(rand.NewSource(20261231))
	sample := func(alphabet string, n int) string {
		b := make([]byte, n)
		for i := range b {
			b[i] = alphabet[rng.Intn(len(alphabet))]
		}
		return string(b)
	}
	classes := []struct {
		name string
		gen  func() string
	}{
		{"bp-style base64url 46", func() string {
			return "bp_" + sample("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", 43)
		}},
		{"hex 64", func() string { return sample("0123456789abcdef", 64) }},
		{"base64url 43", func() string {
			return sample("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", 43)
		}},
	}
	const perClass = 2000
	totalRejected := 0
	for _, c := range classes {
		rejected := 0
		for i := 0; i < perClass; i++ {
			if ValidateCustomerKey(c.gen()) != nil {
				rejected++
			}
		}
		totalRejected += rejected
		t.Logf("false rejects %s: %d/%d", c.name, rejected, perClass)
	}
	t.Logf("false rejects total: %d/%d", totalRejected, perClass*len(classes))
	if rate := float64(totalRejected) / float64(perClass*len(classes)); rate > 0.01 {
		t.Fatalf("false-reject rate %.4f above 1%%", rate)
	}
}
