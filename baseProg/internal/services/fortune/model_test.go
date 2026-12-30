package fortune

import "testing"

func TestCanonicalHashStable(t *testing.T) {
	verses := []string{"الا یا ایها الساقی ادر کأسا و ناولها", "که عشق آسان نمود اول ولی افتاد مشکل‌ها"}
	a := canonicalHash("غزل شمارهٔ ۱", verses)
	b := canonicalHash("غزل شمارهٔ ۱", append([]string(nil), verses...))
	if a != b {
		t.Fatalf("expected identical hashes for identical input, got %q vs %q", a, b)
	}
}

func TestCanonicalHashChangesWithContent(t *testing.T) {
	base := canonicalHash("title", []string{"a", "b"})
	if h := canonicalHash("title", []string{"a", "c"}); h == base {
		t.Fatalf("expected different hash when a verse changes")
	}
	if h := canonicalHash("title", []string{"b", "a"}); h == base {
		t.Fatalf("expected different hash when verse order changes")
	}
	if h := canonicalHash("title", []string{"a"}); h == base {
		t.Fatalf("expected different hash when a verse is dropped")
	}
	if h := canonicalHash("other title", []string{"a", "b"}); h == base {
		t.Fatalf("expected different hash when the title changes")
	}
}

// Persian text (including ZWNJ, U+200C) must survive unchanged — this is
// the same text a real Ganjoor response would contain.
func TestCanonicalHashPreservesPersianText(t *testing.T) {
	verses := []string{"به بویِ نافه‌ای کآخِر صبا زان طُرّه بُگشاید", "ز تابِ جَعدِ مشکینش چه خون افتاد در دل‌ها"}
	h1 := canonicalHash("غزل شمارهٔ ۱", verses)
	h2 := canonicalHash("غزل شمارهٔ ۱", verses)
	if h1 != h2 {
		t.Fatalf("hash of identical Persian text should be stable")
	}
	if h1 == "" {
		t.Fatalf("expected a non-empty hash")
	}
}
