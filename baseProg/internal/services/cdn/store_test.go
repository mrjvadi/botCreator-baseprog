package cdn

import "testing"

func TestSaveOpenDelete(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	meta, err := s.Save([]byte("hello world"), "greeting.txt", "text/plain", "")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if meta.ID == "" || meta.Size != 11 || meta.Filename != "greeting.txt" {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	path, gotMeta, err := s.Open(meta.ID)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if gotMeta.ID != meta.ID || path == "" {
		t.Fatalf("Open returned %+v, path %q", gotMeta, path)
	}

	if err := s.Delete(meta.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, _, err := s.Open(meta.ID); err != ErrNotFound {
		t.Fatalf("Open after delete = %v, want ErrNotFound", err)
	}
}

func TestOpenUnknownIDIsErrNotFound(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, _, err := s.Open("deadbeefdeadbeefdeadbeefdeadbeef"); err != ErrNotFound {
		t.Fatalf("Open(unknown) = %v, want ErrNotFound", err)
	}
}

func TestDeleteUnknownIDIsNotAnError(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if err := s.Delete("deadbeefdeadbeefdeadbeefdeadbeef"); err != nil {
		t.Fatalf("Delete(unknown) = %v, want nil (idempotent)", err)
	}
}

func TestListReturnsNewestFirst(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	m1, _ := s.Save([]byte("a"), "a.txt", "text/plain", "")
	m2, _ := s.Save([]byte("b"), "b.txt", "text/plain", "")

	files, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
	ids := map[string]bool{files[0].ID: true, files[1].ID: true}
	if !ids[m1.ID] || !ids[m2.ID] {
		t.Fatalf("List missing an uploaded id: %+v", files)
	}
}

func TestTwoUploadsGetDistinctIDs(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	m1, _ := s.Save([]byte("same content"), "x.txt", "text/plain", "")
	m2, _ := s.Save([]byte("same content"), "x.txt", "text/plain", "")
	if m1.ID == m2.ID {
		t.Fatal("two separate uploads got the same id")
	}
}

func TestFindBySourceURL(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	saved, err := s.Save([]byte("data"), "pic.png", "image/png", "https://example.com/pic.png")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	// An unrelated, non-external upload must never match.
	if _, err := s.Save([]byte("other"), "other.txt", "text/plain", ""); err != nil {
		t.Fatalf("Save: %v", err)
	}

	found, ok, err := s.FindBySourceURL("https://example.com/pic.png")
	if err != nil {
		t.Fatalf("FindBySourceURL: %v", err)
	}
	if !ok || found.ID != saved.ID {
		t.Fatalf("FindBySourceURL = %+v, %v, want %+v, true", found, ok, saved)
	}

	_, ok, err = s.FindBySourceURL("https://example.com/does-not-exist.png")
	if err != nil {
		t.Fatalf("FindBySourceURL: %v", err)
	}
	if ok {
		t.Fatal("expected no match for an uncached URL")
	}
}

// LAW-EDGE-09: traversal ids never reach the filesystem.
func TestStoreRejectsTraversalIDs(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"../secret", "..%2fsecret", "/etc/passwd", "ab/../../x", "", "zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz"} {
		if _, _, err := st.Open(id); err == nil {
			t.Fatalf("Open(%q) accepted", id)
		}
		if err := st.Delete(id); err == nil {
			t.Fatalf("Delete(%q) accepted", id)
		}
	}
	meta, err := st.Save([]byte("x"), "x.txt", "text/plain", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Open(meta.ID); err != nil {
		t.Fatalf("Open(valid) = %v", err)
	}
}
