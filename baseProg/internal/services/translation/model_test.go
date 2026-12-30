package translation

import (
	"errors"
	"strings"
	"testing"

	"baseprog/internal/core"
)

func TestValidLanguageTag(t *testing.T) {
	valid := []string{"en", "fa", "en-US", "zh-Hans", "pt-BR", "auto-x"}
	invalid := []string{"", "e", "english", "en_US", "en US", strings.Repeat("a", 40), "123"}
	for _, tag := range valid {
		if !validLanguageTag(tag) {
			t.Errorf("validLanguageTag(%q) = false, want true", tag)
		}
	}
	for _, tag := range invalid {
		if validLanguageTag(tag) {
			t.Errorf("validLanguageTag(%q) = true, want false", tag)
		}
	}
}

func TestTranslateRequestSegments(t *testing.T) {
	if _, err := (TranslateRequest{}).segments(); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty request: err=%v, want ErrBadRequest", err)
	}
	if _, err := (TranslateRequest{Text: "a", Texts: []string{"b"}}).segments(); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("both text and texts: err=%v, want ErrBadRequest", err)
	}
	segs, err := (TranslateRequest{Text: "hello"}).segments()
	if err != nil || len(segs) != 1 || segs[0] != "hello" {
		t.Fatalf("single text: segs=%v err=%v", segs, err)
	}
	segs, err = (TranslateRequest{Texts: []string{"a", "b"}}).segments()
	if err != nil || len(segs) != 2 {
		t.Fatalf("batch texts: segs=%v err=%v", segs, err)
	}
}

func TestValidateSegments(t *testing.T) {
	if err := validateSegments(nil, 5, 100); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty segments: err=%v, want ErrBadRequest", err)
	}
	if err := validateSegments([]string{"a", "b", "c"}, 2, 100); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("too many segments: err=%v, want ErrBadRequest", err)
	}
	if err := validateSegments([]string{""}, 5, 100); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("empty segment: err=%v, want ErrBadRequest", err)
	}
	if err := validateSegments([]string{"a\xff\xfeb"}, 5, 100); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("invalid utf8: err=%v, want ErrBadRequest", err)
	}
	if err := validateSegments([]string{strings.Repeat("x", 50), strings.Repeat("y", 60)}, 5, 100); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("over total byte limit: err=%v, want ErrBadRequest", err)
	}
	if err := validateSegments([]string{"سلام", "hello"}, 5, 1000); err != nil {
		t.Fatalf("valid segments: unexpected err=%v", err)
	}
}

func TestNewRequestIDIsRandomAndNotDerivedFromInput(t *testing.T) {
	seen := make(map[string]bool)
	for i := 0; i < 50; i++ {
		id := newRequestID()
		if len(id) != 32 { // 16 bytes hex-encoded
			t.Fatalf("newRequestID() = %q, want 32 hex chars", id)
		}
		if seen[id] {
			t.Fatalf("newRequestID() produced a duplicate: %q", id)
		}
		seen[id] = true
	}
}

func TestNormalizeSource(t *testing.T) {
	if got := normalizeSource(""); got != "auto" {
		t.Fatalf("normalizeSource(\"\") = %q, want auto", got)
	}
	if got := normalizeSource("  en "); got != "en" {
		t.Fatalf("normalizeSource(%q) = %q, want en", "  en ", got)
	}
}
