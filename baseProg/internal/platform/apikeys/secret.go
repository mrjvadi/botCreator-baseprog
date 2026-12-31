package apikeys

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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
