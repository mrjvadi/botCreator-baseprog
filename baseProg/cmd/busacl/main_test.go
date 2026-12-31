package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"baseprog/internal/platform/busid"
)

// LAW-BASEPROG-INTERNAL-12: provisioning writes each seed into
// exactly one bundle; the root and the app bundle never contain the
// panel/consumer seed, and the panel bundle contains only its own.
func TestKeygenSplitBundlesAndFlatMigration(t *testing.T) {
	root := t.TempDir()
	if err := keygen([]string{"-dir", root}); err != nil {
		t.Fatal(err)
	}
	assertBundle := func(bundle string, want []string) {
		t.Helper()
		dir := filepath.Join(root, bundle)
		if err := busid.ValidateIdentityBundle(dir, want); err != nil {
			t.Fatalf("bundle %s: %v", bundle, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		seeds := 0
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".seed") {
				seeds++
				info, err := e.Info()
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0o600 {
					t.Fatalf("%s/%s mode %o, want 600", bundle, e.Name(), info.Mode().Perm())
				}
			}
		}
		if seeds != len(want) {
			t.Fatalf("bundle %s has %d seeds, want %d", bundle, seeds, len(want))
		}
		if _, err := os.Stat(filepath.Join(dir, "registry.json")); err != nil {
			t.Fatalf("bundle %s registry: %v", bundle, err)
		}
	}
	assertBundle("app", busid.AppIdentities)
	assertBundle("admin-panel", []string{busid.AdminPanel})
	assertBundle("creatorbot", []string{busid.CreatorBot})
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".seed") {
			t.Fatalf("identity root still holds seed %s", e.Name())
		}
	}
	// Legacy flat seed migrates into its bundle on the next run and
	// keeps the same public key.
	panelSeed := filepath.Join(root, "admin-panel", "admin-panel.seed")
	before, err := busid.LoadSigner(filepath.Join(root, "admin-panel"), busid.AdminPanel)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(panelSeed, filepath.Join(root, "admin-panel.seed")); err != nil {
		t.Fatal(err)
	}
	if err := keygen([]string{"-dir", root}); err != nil {
		t.Fatal(err)
	}
	after, err := busid.LoadSigner(filepath.Join(root, "admin-panel"), busid.AdminPanel)
	if err != nil {
		t.Fatal(err)
	}
	if before.PublicKey() != after.PublicKey() {
		t.Fatal("flat migration changed the panel public key")
	}
	if _, err := os.Stat(filepath.Join(root, "admin-panel.seed")); !os.IsNotExist(err) {
		t.Fatalf("flat panel seed remains after migration: %v", err)
	}
}
