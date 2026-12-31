package apikeys

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// manualProbesRound5 collects every inspector probe family from
// rounds 1-4 (A2-P1-02). Round 5 design: none of them — and no
// other manual value — is accepted on create, rotate, or the
// migration destination.
func manualProbesRound5() []string {
	alpha37 := "0123456789abcdefghijklmnopqrstuvwxyz-"
	mul := func(n int) string {
		x, out := 1, make([]byte, n)
		for i := range out {
			out[i] = alpha37[x]
			x = (x * 5) % 37
		}
		return string(out)
	}
	tampered := []byte(mul(44))
	tampered[0] = 'z'          // modular multiplication, head tampered
	affine := make([]byte, 32) // bp_ body from bytes x = 5x+3
	x := byte(1)
	for i := range affine {
		affine[i] = x
		x = x*5 + 3
	}
	return []string{
		"0123456789ab",                                 // guessable, 12 chars
		"0123456789ab0123456789ab01234567",             // round 1: 12 distinct
		"abcdefghijklabcdefghijklabcdefgh",             // round 1: 12 distinct
		"acegikmoqsuwy13579bdfhjlnprtvxz0",             // step 2
		"adgjmpsvy258behknqtwz147cfilorux",             // step 3
		"a1b2c3d4e5f6g7h8i9j0k1l2m3n4o5p6",             // interleaved
		"13579bdfhjlnprtvxz02468acegikmoq",             // odd then even
		"2j7pdv95masgyc8pdvj1fbsgym4ievj1p7lhym4sao",   // 7-strand interleaved step 3
		"0136aflstvy27dklnquz5cdfimrx457aejpwxz26bho",  // step cycle 1..7
		"0136aflsAJT4gtuwzDIOV3cmxJWXZ26bhowFP0cpqsvz", // step cycle 1..13
		mul(32), mul(44), string(tampered), // modular multiplication
		"bp_" + base64.RawURLEncoding.EncodeToString(affine),                                       // affine bytes in bp_
		"correct-horse-battery-staple-sunshine",                                                    // phrase, lowercase
		"Correct-Horse-Battery-Staple-Sunshine-Moonlight",                                          // phrase, capitalized
		"Correct_Horse_Battery_Staple_Sunshine_Moonlight",                                          // phrase, underscore
		"correcthorsebatterystaplesunshinemoonlightx",                                              // phrase, no separator
		"correct-horse-battery-staple-sunshine-moonlight-river-mountain",                           // phrase, long
		strings.Repeat("0123456789abcdef", 4),                                                      // sequential hex
		"bp_" + walk("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_", 0, 1, 43), // bp_ sequential
		"9f2c7a41b8e03d65f1a94c72e8b05d36a7f1c94e2b6085d3f7a1c9e4b25680d7f",                        // former allowed hex
		"bp_X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e",                                          // former allowed bp_
		"X9kQ2mZ7pL4vN8wR3tY6sD1fG5hJ0aBcE7uI9oP2qW5e",                                             // former allowed base64url
		" short-with-spaces ",                                                                      // whitespace-padded manual value
	}
}

// A2-P1-02 round 5 negative gate: every probe from rounds 1-4 is
// rejected on create, rotate, and migration destination with the
// explicit server-generated-only error, creates no record, does
// not disturb the existing/legacy key, and is never echoed.
func TestManualKeyForbiddenAllProbesAllPaths(t *testing.T) {
	ctx := context.Background()
	s := NewStore(newTestRedis(t), map[string]string{"legacy-source-key": "free"})
	rec, existing, err := s.CreateV2(ctx, CreateInput{Owner: "proj-a", Plan: "free", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	count := func() int {
		recs, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return len(recs)
	}
	before := count()
	for _, probe := range manualProbesRound5() {
		check := func(path string, err error) {
			t.Helper()
			if !errors.Is(err, ErrManualKeyForbidden) {
				t.Fatalf("%s manual probe %q err=%v, want ErrManualKeyForbidden", path, probe, err)
			}
			if !strings.Contains(err.Error(), "کلید فقط سروری تولید می‌شود") {
				t.Fatalf("%s error not explicit: %v", path, err)
			}
			if strings.Contains(err.Error(), probe) {
				t.Fatalf("%s error echoes the manual value", path)
			}
		}
		_, _, err := s.CreateV2(ctx, CreateInput{Key: probe, Owner: "proj-a", Plan: "free", Scopes: []string{"news"}})
		check("create", err)
		_, _, err = s.Rotate(ctx, rec.KeyID, CreateInput{Key: probe})
		check("rotate", err)
		_, _, err = s.MigrateLegacy(ctx, "legacy-source-key",
			CreateInput{Key: probe, Owner: "proj-a", Plan: "free", Scopes: []string{"news"}},
			time.Now().Add(24*time.Hour))
		check("migrate", err)
		if got := count(); got != before {
			t.Fatalf("manual probe %q created a record: count %d -> %d", probe, before, got)
		}
		if _, ok := s.LookupIdentity(probe); ok {
			t.Fatalf("manual probe %q resolves", probe)
		}
		if _, ok := s.LookupIdentity(existing); !ok {
			t.Fatal("existing key disturbed by rejected manual rotate")
		}
		if id, ok := s.LookupIdentity("legacy-source-key"); !ok || !id.Legacy {
			t.Fatal("legacy source disturbed by rejected manual migration")
		}
	}
}

// A2-P1-02 round 5 positive: create/rotate/migrate are
// server-generated, delivered once as the return value, absent
// from list/audit/storage; rotation revokes the previous key
// immediately; legacy works until the deadline and then closes;
// an existing stored key still resolves.
func TestServerGeneratedCreateRotateMigrateJourney(t *testing.T) {
	ctx := context.Background()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { rdb.Close() })
	s := NewStore(rdb, map[string]string{"legacy-journey-key": "free"})
	now := time.Now()
	s.now = func() time.Time { return now }

	assertFormat := func(generated string) {
		t.Helper()
		body, ok := strings.CutPrefix(generated, "bp_")
		if !ok || len(body) != 43 {
			t.Fatalf("generated key format wrong: len=%d", len(generated))
		}
		raw, err := base64.RawURLEncoding.DecodeString(body)
		if err != nil || len(raw) != 32 {
			t.Fatalf("generated key decodes to %d bytes err=%v, want 32", len(raw), err)
		}
	}
	assertAbsent := func(generated string) {
		t.Helper()
		recs, err := s.List(ctx)
		if err != nil {
			t.Fatal(err)
		}
		blob, _ := json.Marshal(recs)
		if strings.Contains(string(blob), generated) {
			t.Fatal("generated key in list")
		}
		entries, err := s.AuditEntries(ctx, 100)
		if err != nil {
			t.Fatal(err)
		}
		blob, _ = json.Marshal(entries)
		if strings.Contains(string(blob), generated) {
			t.Fatal("generated key in audit")
		}
		for _, k := range mr.Keys() {
			if strings.Contains(k, generated) {
				t.Fatal("generated key in storage key name")
			}
			if v, err := rdb.HGetAll(ctx, k).Result(); err == nil {
				for _, field := range v {
					if strings.Contains(field, generated) {
						t.Fatal("generated key in storage value")
					}
				}
			}
		}
	}

	rec, generated, err := s.CreateV2(ctx, CreateInput{Owner: "proj-a", Plan: "pro", Scopes: []string{"news"}})
	if err != nil {
		t.Fatal(err)
	}
	assertFormat(generated)
	if rec.KeyID != HashID(generated) {
		t.Fatal("record key_id is not the hash of the generated key")
	}
	if err := s.Audit(ctx, "operator-1", "admin.keys.create", rec.KeyID, "applied"); err != nil {
		t.Fatal(err)
	}
	assertAbsent(generated)
	if _, ok := s.LookupIdentity(generated); !ok {
		t.Fatal("generated key does not resolve")
	}

	// Rotate: new generated value, previous revoked immediately.
	newRec, rotated, err := s.Rotate(ctx, rec.KeyID, CreateInput{})
	if err != nil {
		t.Fatal(err)
	}
	assertFormat(rotated)
	if rotated == generated || newRec.KeyID == rec.KeyID {
		t.Fatal("rotation reused the previous key")
	}
	if _, ok := s.LookupIdentity(generated); ok {
		t.Fatal("previous key still works after rotation")
	}
	if _, ok := s.LookupIdentity(rotated); !ok {
		t.Fatal("rotated key does not resolve")
	}
	assertAbsent(rotated)

	// Migrate: destination generated; legacy until deadline, then closed.
	_, migrated, err := s.MigrateLegacy(ctx, "legacy-journey-key",
		CreateInput{Owner: "proj-a", Plan: "free", Scopes: []string{"currency"}},
		now.Add(7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	assertFormat(migrated)
	if _, ok := s.LookupIdentity(migrated); !ok {
		t.Fatal("migrated destination does not resolve")
	}
	if id, ok := s.LookupIdentity("legacy-journey-key"); !ok || !id.Legacy {
		t.Fatal("legacy source must work until the deadline")
	}
	assertAbsent(migrated)
	now = now.Add(8 * 24 * time.Hour)
	if _, ok := s.LookupIdentity("legacy-journey-key"); ok {
		t.Fatal("legacy source works after the deadline")
	}
	if _, ok := s.LookupIdentity(migrated); !ok {
		t.Fatal("migrated destination must survive the legacy deadline")
	}
	if _, err := s.CloseLegacy(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.LookupIdentity("legacy-journey-key"); ok {
		t.Fatal("legacy source works after close-legacy")
	}

	// Existing stored key with a non-generated shape still resolves.
	stored := "old-stored-shape-key"
	if err := rdb.HSet(ctx, recordKey(stored),
		"version", "2", "owner", "proj-a", "scopes", "news", "plan", "free",
		"quota_per_minute", "30", "enabled", "1", "status", "active",
		"created_at", "1700000000").Err(); err != nil {
		t.Fatal(err)
	}
	_ = rdb.SAdd(ctx, indexSetKey, HashID(stored)).Err()
	if _, ok := s.LookupIdentity(stored); !ok {
		t.Fatal("existing stored key does not resolve")
	}
}

// A2-P1-02 round 5 measurement: 2000 server-generated samples —
// format, uniqueness, and pooled byte entropy with numbers.
func TestServerGenerated2000FormatUniquenessEntropy(t *testing.T) {
	const n = 2000
	seen := make(map[string]bool, n)
	var freq [256]int
	total := 0
	for i := 0; i < n; i++ {
		k, err := GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
		if seen[k] {
			t.Fatalf("duplicate generated key at sample %d", i)
		}
		seen[k] = true
		body, ok := strings.CutPrefix(k, "bp_")
		if !ok || len(body) != 43 {
			t.Fatalf("sample %d format wrong", i)
		}
		raw, err := base64.RawURLEncoding.DecodeString(body)
		if err != nil || len(raw) != 32 {
			t.Fatalf("sample %d decodes to %d bytes err=%v", i, len(raw), err)
		}
		for _, b := range raw {
			freq[b]++
			total++
		}
	}
	var entropy float64
	distinct := 0
	for _, c := range freq {
		if c > 0 {
			distinct++
			p := float64(c) / float64(total)
			entropy -= p * math.Log2(p)
		}
	}
	t.Logf("generated samples=%d unique=%d bytes=%d distinct_byte_values=%d pooled_byte_entropy=%.4f bits/byte",
		n, len(seen), total, distinct, entropy)
	if len(seen) != n || distinct != 256 || entropy < 7.95 {
		t.Fatalf("unique=%d distinct=%d entropy=%.4f, want %d/256/>=7.95",
			len(seen), distinct, entropy, n)
	}
}
