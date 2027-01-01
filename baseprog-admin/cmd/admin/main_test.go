package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDotEnvStrict(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if err := loadDotEnv(write("ok.env", "WAVE1_OK=1\n# comment\nWAVE1_Q=\"x\"\n")); err != nil {
		t.Fatalf("valid env rejected: %v", err)
	}
	for name, content := range map[string]string{
		"dup":    "WAVE1_A=1\nWAVE1_A=2\n",
		"export": "export WAVE1_B=1\n",
		"quote":  "WAVE1_C=\"unterminated\n",
		"noeq":   "WAVE1_D\n",
	} {
		if err := loadDotEnv(write(name+".env", content)); err == nil {
			t.Fatalf("%s env accepted", name)
		}
	}
	if err := loadDotEnv(filepath.Join(dir, "missing.env")); err != nil {
		t.Fatalf("missing env file must not error: %v", err)
	}
}

func TestValidateListenAddr(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8091", "localhost:8091"} {
		if err := validateListenAddr(addr, false); err != nil {
			t.Fatalf("%s rejected: %v", addr, err)
		}
	}
	if err := validateListenAddr("0.0.0.0:8091", false); err == nil {
		t.Fatal("non-loopback bind accepted without opt-in")
	}
	// Round 2: a bare :port binds every interface and is refused
	// without the explicit opt-in, accepted with it (compose).
	if err := validateListenAddr(":8091", false); err == nil {
		t.Fatal("bare :port bind accepted without opt-in")
	}
	if err := validateListenAddr(":8091", true); err != nil {
		t.Fatalf("bare :port with opt-in rejected: %v", err)
	}
	if err := validateListenAddr("0.0.0.0:8091", true); err != nil {
		t.Fatalf("explicit opt-in rejected: %v", err)
	}
}
