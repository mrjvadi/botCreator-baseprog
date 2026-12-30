// Package fortune implements فال حافظ — a culturally framed fortune
// service: an authentic Hafez ghazal (from Ganjoor), verse metadata, and
// an optional licensed interpretation, with both random and deterministic
// daily selection. See plans/010-hafez-fortune-service.md for the full
// spec, including its "Why this matters" note: this is a cultural
// entertainment feature, not a prediction engine, and every response
// carries a disclaimer saying so.
package fortune

import (
	"crypto/sha256"
	"encoding/hex"
)

// Disclaimer is the mandatory cultural-use notice every fortune-bearing
// response (hafez/daily/item) carries — required by plans/010's "Why
// this matters" and "Done criteria". Never omit it, and never let a
// caller suppress it.
const Disclaimer = "این فال حافظ صرفاً جنبهٔ فرهنگی و سرگرمی دارد؛ متن اصیل غزل حافظ شیرازی است و نباید به‌عنوان توصیهٔ پزشکی، مالی، حقوقی یا هر تصمیم سرنوشت‌ساز دیگر در نظر گرفته شود."

// Interpretation is a separately licensed reading of a ghazal, kept
// distinct from the poem itself because Hafez's own text is public
// domain while a modern interpretation is not automatically so (see
// plans/010 "Sources and rights"). Ship only original or permissively
// licensed text here, with clear provenance — as of this build, no such
// source was available (Ganjoor's own poemSummary/coupletSummary fields
// are excluded on purpose: their license terms are unclear, so every
// Fortune.Interpretation is nil — see plans/010's STOP conditions and
// this package's ganjoor.go for where that content is deliberately
// dropped).
type Interpretation struct {
	Text       string `json:"text" bson:"text"`
	Source     string `json:"source" bson:"source"`
	License    string `json:"license" bson:"license"`
	Provenance string `json:"provenance" bson:"provenance"`
}

// Fortune is a single Hafez ghazal as returned by the hafez/daily/item
// endpoints. Verses is a slice, so equality checks against Go's `!=`
// don't compile (see news/movies' `before != a` pattern) — ContentHash
// stands in as the canonical comparison key the store uses to decide
// whether a corpus sync actually changed anything (plans/010 step 1).
type Fortune struct {
	ID             string          `json:"id" bson:"_id"`
	PoemID         int             `json:"poem_id" bson:"poem_id"`
	Order          int             `json:"order" bson:"order"` // 1-based position in Ganjoor's own divan ordering
	Title          string          `json:"title" bson:"title"`
	Verses         []string        `json:"verses" bson:"verses"` // ordered hemistich lines, Ganjoor's vOrder order
	Interpretation *Interpretation `json:"interpretation,omitempty" bson:"interpretation,omitempty"`
	Source         string          `json:"source" bson:"source"`
	SourceURL      string          `json:"source_url" bson:"source_url"`
	License        string          `json:"license" bson:"license"`
	ContentHash    string          `json:"-" bson:"content_hash"`

	// Selection metadata: filled in per-response by the service (hafez/
	// daily/item handlers), never persisted (bson:"-") and never part of
	// ContentHash / the corpus-change comparison. SelectedAt is a string
	// (RFC3339), not time.Time, so omitempty actually omits it when unset
	// — a zero time.Time is never "empty" to encoding/json.
	Disclaimer string `json:"disclaimer,omitempty" bson:"-"`
	SelectedAt string `json:"selected_at,omitempty" bson:"-"`
	Method     string `json:"method,omitempty" bson:"-"` // "random" | "daily"
	Date       string `json:"date,omitempty" bson:"-"`   // Tehran calendar date; "daily" only
}

// canonicalHash hashes title+verses in order, so any change to the text
// (including reordering) changes the hash. Not a security boundary —
// just a cheap way to answer "did this ghazal's content change" without
// comparing slices field-by-field.
func canonicalHash(title string, verses []string) string {
	h := sha256.New()
	h.Write([]byte(title))
	h.Write([]byte{0})
	for _, v := range verses {
		h.Write([]byte(v))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}
