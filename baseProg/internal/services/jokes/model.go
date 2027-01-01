package jokes

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

// Joke is a single moderated joke: either a one-part joke (Text) or a
// setup/delivery two-part joke (Setup+Delivery) — mirrors JokeAPI's own
// "single"/"twopart" split, which every provider adapter normalizes into.
// Deliberately comparable (no slices/maps) so store.go can detect content
// changes with a plain `!=`, the same trick news.Article and movies.Movie
// use.
type Joke struct {
	ID          string    `json:"id" bson:"_id"`
	Text        string    `json:"text,omitempty" bson:"text,omitempty"`
	Setup       string    `json:"setup,omitempty" bson:"setup,omitempty"`
	Delivery    string    `json:"delivery,omitempty" bson:"delivery,omitempty"`
	Language    string    `json:"language" bson:"language"`
	Category    string    `json:"category" bson:"category"`
	Safe        bool      `json:"safe" bson:"safe"`
	Source      string    `json:"source" bson:"source"`
	License     string    `json:"license" bson:"license"`
	Attribution string    `json:"attribution,omitempty" bson:"attribution,omitempty"`
	UpdatedAt   time.Time `json:"updated_at" bson:"updated_at"`
}

// contentID is the stable identity of a joke's content: SHA-256 over its
// normalized language plus text (or setup+delivery). The same joke served
// by two different providers — or served twice by the same provider on
// two sync cycles — collapses onto one stored document instead of
// duplicating, which is what plan 009 calls "SHA-256 content-ID dedup".
func contentID(language string, parts ...string) string {
	norm := make([]string, len(parts))
	for i, p := range parts {
		norm[i] = strings.Join(strings.Fields(strings.ToLower(p)), " ")
	}
	h := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(language)) + "\x1f" + strings.Join(norm, "\x1f")))
	return hex.EncodeToString(h[:])
}

// Filter parameterizes random/search/categories reads. Safe == nil means
// "no safety restriction" (only reachable when JOKES_ALLOW_UNSAFE=true and
// the caller explicitly asked for it — see service.go's resolveSafe);
// Safe == &true restricts to moderated-safe jokes, the default everywhere.
type Filter struct {
	Query, Language, Category string
	Safe                      *bool
	Limit, Skip               int
}

// mergeJoke merges two copies of the same content ID with the most
// restrictive safety winning (E2-P1-03): a safe copy never overrides an
// unsafe mark, in any order, inside one provider or across providers.
func mergeJoke(prev, next Joke) Joke {
	next.Safe = prev.Safe && next.Safe
	return next
}

// putJoke inserts j into out, merging restrictively with any existing
// copy of the same ID instead of overwriting its safety mark.
func putJoke(out map[string]Joke, j Joke) {
	if prev, ok := out[j.ID]; ok {
		j = mergeJoke(prev, j)
	}
	out[j.ID] = j
}
