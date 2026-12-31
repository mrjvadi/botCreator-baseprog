package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A2-P1-19 round 3 P2: elastic-init.sh builds the user JSON with a
// real encoder, so a password containing a quote, backslash and
// dollar arrives byte-exact and is never printed. curl is stubbed;
// no cluster is contacted and the password is a fake test value.
func TestElasticInitJSONEncoding(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		if _, err := exec.LookPath("jq"); err != nil {
			t.Skip("neither python3 nor jq available for the script encoder")
		}
	}
	root := filepath.Join("..", "..", "..")
	script, err := os.ReadFile(filepath.Join(root, "scripts", "elastic-init.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(script), `"password":"${`) ||
		strings.Contains(string(script), `\"password\":\"${`) {
		t.Fatal("password still interpolated into JSON by string")
	}

	dir := t.TempDir()
	capture := filepath.Join(dir, "capture")
	stub := "#!/usr/bin/env bash\n" +
		"while [ $# -gt 0 ]; do\n" +
		"  if [ \"$1\" = \"-d\" ]; then shift; printf '%s\\n---\\n' \"$1\" >> \"$CURL_CAPTURE\"; fi\n" +
		"  if [ \"$1\" = \"--data-binary\" ]; then shift; cat \"${1#@}\" >> \"$CURL_CAPTURE\"; printf '\\n---\\n' >> \"$CURL_CAPTURE\"; fi\n" +
		"  shift\ndone\n"
	if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	password := `p"a\s$word'with'quote$HOME`
	cmd := exec.Command(bash, filepath.Join(root, "scripts", "elastic-init.sh"))
	cmd.Env = append(os.Environ(),
		"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CURL_CAPTURE="+capture,
		"ELASTIC_URL=http://127.0.0.1:9",
		"ELASTIC_PASSWORD=bootstrap-fake-value",
		"ELASTIC_APP_PASSWORD="+password,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	if strings.Contains(string(out), password) {
		t.Fatal("password printed by script")
	}
	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimSpace(string(data)), "\n---"), "\n---\n")
	if len(parts) != 2 {
		t.Fatalf("captured %d request bodies, want role+user", len(parts))
	}
	var user struct {
		Password string   `json:"password"`
		Roles    []string `json:"roles"`
	}
	if err := json.Unmarshal([]byte(parts[1]), &user); err != nil {
		t.Fatalf("user body is not valid JSON: %v", err)
	}
	if user.Password != password {
		t.Fatal("password did not survive JSON encoding byte-exact")
	}
	if len(user.Roles) != 1 || user.Roles[0] != "baseprog-app" {
		t.Fatalf("roles=%v", user.Roles)
	}
}
