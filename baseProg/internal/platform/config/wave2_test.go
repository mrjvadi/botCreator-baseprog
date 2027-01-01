package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A2-P1-06/A2-P2-15: strict yaml everywhere, dotenv export/inline
// comment/quoted multiline, config dir from explicit base.
func TestWave2StrictConfigAndDotEnv(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(bad, []byte("enabled: true\ntypo_field: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var dst struct {
		Enabled bool `yaml:"enabled"`
	}
	if err := decodeYAMLStrict(bad, &dst); err == nil {
		t.Fatal("unknown yaml field must be an error")
	}
	if err := os.WriteFile(bad, []byte("enabled: [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := decodeYAMLStrict(bad, &dst); err == nil {
		t.Fatal("malformed yaml must be an error")
	}

	envFile := filepath.Join(dir, ".env")
	content := "export WAVE2_A=one # inline comment\nWAVE2_B=\"line1\nline2\"\nWAVE2_C='single'\n# comment\n\nWAVE2_D=plain\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"WAVE2_A", "WAVE2_B", "WAVE2_C", "WAVE2_D"} {
		os.Unsetenv(k)
		defer os.Unsetenv(k)
	}
	loadDotEnv(envFile)
	if os.Getenv("WAVE2_A") != "one" || os.Getenv("WAVE2_B") != "line1\nline2" ||
		os.Getenv("WAVE2_C") != "single" || os.Getenv("WAVE2_D") != "plain" {
		t.Fatalf("dotenv parse wrong: %q %q %q %q",
			os.Getenv("WAVE2_A"), os.Getenv("WAVE2_B"), os.Getenv("WAVE2_C"), os.Getenv("WAVE2_D"))
	}
	t.Setenv("BASEPROG_CONFIG_DIR", dir)
	if configDir() != dir {
		t.Fatalf("configDir=%q want %q", configDir(), dir)
	}
}
