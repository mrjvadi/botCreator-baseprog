package translation

import (
	"crypto/sha256"
	"encoding/hex"
)

// cacheKey is SHA-256(text + source + target + provider), exactly as the
// plan specifies. \x1f (unit separator) joins the fields so that, e.g.,
// text="ab"+source="c" can never collide with text="a"+source="bc" — a
// plain concatenation would let neighboring fields bleed into each other.
//
// This hash is still sensitive: it is a fixed, reproducible fingerprint of
// specific text, so a short or guessable input can be reversed by brute
// force (a dictionary of candidate phrases hashed and compared). That is
// exactly why this cache defaults to disabled and requires an explicit
// TRANSLATION_CACHE_SENSITIVE=false override — see README.md/API.md.
func cacheKey(text, source, target, provider string) string {
	h := sha256.Sum256([]byte(text + "\x1f" + source + "\x1f" + target + "\x1f" + provider))
	return "translation:cache:" + hex.EncodeToString(h[:])
}
