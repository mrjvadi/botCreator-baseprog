package translation

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"baseprog/internal/core"
)

// TranslateRequest is the translate endpoint's body. Exactly one of Text
// (single segment) or Texts (batch) must be set. Source is a BCP-47 tag or
// "auto"/empty for provider-detected source language; Target is required.
type TranslateRequest struct {
	Text   string   `json:"text,omitempty"`
	Texts  []string `json:"texts,omitempty"`
	Source string   `json:"source"`
	Target string   `json:"target"`
}

// segments returns the request's text as a slice regardless of whether the
// caller used "text" or "texts" — never both, never neither.
func (r TranslateRequest) segments() ([]string, error) {
	switch {
	case r.Text != "" && len(r.Texts) > 0:
		return nil, fmt.Errorf("%w: specify either \"text\" or \"texts\", not both", core.ErrBadRequest)
	case len(r.Texts) > 0:
		return r.Texts, nil
	case r.Text != "":
		return []string{r.Text}, nil
	default:
		return nil, fmt.Errorf("%w: missing \"text\"", core.ErrBadRequest)
	}
}

// TranslateResponse mirrors a single "text" request with TranslatedText or
// a batch "texts" request with TranslatedTexts — never both. DetectedLanguage
// and Confidence reflect the first segment's detection when Source was
// "auto"; RequestID is a random correlation token, never derived from the
// request text so it can never encode or leak it.
type TranslateResponse struct {
	TranslatedText   string   `json:"translated_text,omitempty"`
	TranslatedTexts  []string `json:"translated_texts,omitempty"`
	SourceLanguage   string   `json:"source_language"`
	DetectedLanguage string   `json:"detected_language,omitempty"`
	Confidence       float64  `json:"confidence,omitempty"`
	TargetLanguage   string   `json:"target_language"`
	Provider         string   `json:"provider"`
	RequestID        string   `json:"request_id"`
	Cached           bool     `json:"cached,omitempty"`
}

// DetectRequest is the detect endpoint's body: a single text segment.
type DetectRequest struct {
	Text string `json:"text"`
}

// DetectResponse reports the provider's best-guess language for Text.
type DetectResponse struct {
	Language   string  `json:"language"`
	Confidence float64 `json:"confidence"`
	Provider   string  `json:"provider"`
	RequestID  string  `json:"request_id"`
}

// languageTagPattern is a pragmatic BCP-47 subset: a 2-4 letter primary
// subtag (covers real ISO 639-1/639-2 codes and this service's own "auto"
// sentinel for provider-detected source) followed by any number of 1-8
// char alphanumeric subtags (script, region, variant, and single-char
// singletons like the "x" that introduces a private-use extension). It
// rejects obvious garbage without attempting to be a full BCP-47/IANA
// registry validator.
var languageTagPattern = regexp.MustCompile(`^[A-Za-z]{2,4}(-[A-Za-z0-9]{1,8})*$`)

func validLanguageTag(tag string) bool {
	return tag != "" && len(tag) <= 35 && languageTagPattern.MatchString(tag)
}

// validateSegments enforces the size/shape limits from the plan: UTF-8,
// non-empty, a maximum segment count, and a maximum total input size
// across all segments. Every returned error carries only counts/sizes —
// never any of the text itself.
func validateSegments(segments []string, maxSegments, maxBytes int) error {
	if len(segments) == 0 {
		return fmt.Errorf("%w: missing text", core.ErrBadRequest)
	}
	if len(segments) > maxSegments {
		return fmt.Errorf("%w: too many segments (max %d)", core.ErrBadRequest, maxSegments)
	}
	total := 0
	for i, text := range segments {
		if text == "" {
			return fmt.Errorf("%w: segment %d is empty", core.ErrBadRequest, i)
		}
		// encoding/json already silently replaces any invalid UTF-8 byte in
		// the request body with U+FFFD while decoding the JSON string (Go's
		// documented, non-error behavior) — by the time text reaches here
		// utf8.ValidString is always true even for genuinely malformed
		// input, so it alone can never catch this. A replacement rune is
		// the observable trace that substitution happened; reject on it
		// too (accepting the rare false positive against a segment that
		// legitimately contains U+FFFD, since a caller with truly binary
		// junk in "text" is the case this guards against).
		if !utf8.ValidString(text) || strings.ContainsRune(text, utf8.RuneError) {
			return fmt.Errorf("%w: segment %d is not valid UTF-8", core.ErrBadRequest, i)
		}
		total += len(text)
		if total > maxBytes {
			return fmt.Errorf("%w: input exceeds %d bytes", core.ErrBadRequest, maxBytes)
		}
	}
	return nil
}

// newRequestID returns a random correlation token for a response. It is
// never derived from request text or any credential, so unlike a
// content-hash ID it cannot leak information about either.
func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failing is extraordinary; fall back to a
		// timestamp-based token rather than an empty request ID.
		return "req-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	return hex.EncodeToString(b[:])
}

func normalizeSource(source string) string {
	source = strings.ToLower(strings.TrimSpace(source))
	if source == "" {
		return "auto"
	}
	return source
}
