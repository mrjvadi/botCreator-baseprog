package translation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// cacheKey is HMAC-SHA256(serverSecret, owner + keyID + text + source +
// target + provider). The server secret makes the key unguessable from
// the text alone (no dictionary reversal), and the credential-derived
// owner/key scope means one caller can never observe another caller's
// cached translation or its existence (D2-P1-15). \x1f joins fields so
// neighboring fields cannot bleed into each other. Languages are
// lower-cased so AUTO/fa and auto/FA share one entry.
func cacheKey(secret []byte, owner, keyID, text, source, target, provider string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(strings.Join([]string{
		owner, keyID, text,
		strings.ToLower(source), strings.ToLower(target), provider,
	}, "\x1f")))
	return "translation:cache:" + hex.EncodeToString(mac.Sum(nil))
}
