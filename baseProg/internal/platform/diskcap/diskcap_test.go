package diskcap

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCapAndWarn(t *testing.T) {
	if CapBytes != 2_000_000_000 {
		t.Fatalf("cap = %d", CapBytes)
	}
	if WarnBytes != 1_600_000_000 {
		t.Fatalf("warn = %d", WarnBytes)
	}
	if LevelOf(0) != LevelOK || LevelOf(WarnBytes) != LevelWarn || LevelOf(CapBytes+1) != LevelOver {
		t.Fatal("levels wrong")
	}
}

func TestCheckFailClosed(t *testing.T) {
	if err := Check(CapBytes-10, 10); err != nil {
		t.Fatalf("exact cap rejected: %v", err)
	}
	if err := Check(CapBytes-10, 11); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("crossing write not rejected: %v", err)
	}
	if err := Check(CapBytes+1, 0); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("already over not rejected: %v", err)
	}
	if err := Check(-1, 0); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("negative not rejected: %v", err)
	}
}

func TestDirUsageAndCheckDir(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.bin"), make([]byte, 1234), 0o600); err != nil {
		t.Fatal(err)
	}
	used, err := DirUsage(dir)
	if err != nil || used != 1234 {
		t.Fatalf("usage = %d err=%v", used, err)
	}
	if err := CheckDir(dir, CapBytes); !errors.Is(err, ErrCapExceeded) {
		t.Fatalf("oversize write not rejected: %v", err)
	}
	if err := CheckDir(filepath.Join(dir, "missing"), 1); err != nil {
		t.Fatalf("missing dir should measure 0: %v", err)
	}
}
