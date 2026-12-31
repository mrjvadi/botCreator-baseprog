package config

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Round 4 P2: neither password reaches curl argv. The bootstrap
// credential travels in a mode-600 curl config file and the user
// JSON in a mode-600 body file, both inside a temp dir removed by
// trap. A stub curl captures argv, the config and the bodies at
// call time; passwords carry quote, backslash, dollar, newline and
// tab and must survive byte-exact and never be printed.
func TestElasticInitPasswordNotInArgv(t *testing.T) {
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
	for _, banned := range []string{`-u "elastic:`, `-d "$user_body"`, "--user"} {
		if strings.Contains(string(script), banned) {
			t.Fatalf("script still passes a secret via argv: %s", banned)
		}
	}

	dir := t.TempDir()
	argvCapture := filepath.Join(dir, "argv")
	bodyCapture := filepath.Join(dir, "bodies")
	confCapture := filepath.Join(dir, "conf")
	pathCapture := filepath.Join(dir, "paths")
	stub := "#!/usr/bin/env bash\n" +
		"printf '%s\\n' \"$@\" >> \"$ARGV_CAPTURE\"\n" +
		"while [ $# -gt 0 ]; do\n" +
		"  case \"$1\" in\n" +
		"    -K) shift; cat \"$1\" >> \"$CONF_CAPTURE\"; printf '%s\\n' \"$1\" >> \"$PATH_CAPTURE\";\n" +
		"        stat -c '%a' \"$1\" >> \"$PATH_CAPTURE\" ;;\n" +
		"    -d) shift; printf '%s\\n---\\n' \"$1\" >> \"$BODY_CAPTURE\" ;;\n" +
		"    --data-binary) shift; cat \"${1#@}\" >> \"$BODY_CAPTURE\"; printf '\\n---\\n' >> \"$BODY_CAPTURE\";\n" +
		"        printf '%s\\n' \"${1#@}\" >> \"$PATH_CAPTURE\"; stat -c '%a' \"${1#@}\" >> \"$PATH_CAPTURE\" ;;\n" +
		"  esac\n" +
		"  shift\ndone\n"
	if err := os.WriteFile(filepath.Join(dir, "curl"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	bootstrap := "boot\"strap\\pa$$word\nwith\ttab"
	password := "p\"a\\s$word'with'quote$HOME\nline\ttab"
	cmd := exec.Command(bash, filepath.Join(root, "scripts", "elastic-init.sh"))
	cmd.Env = append(os.Environ(),
		"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"ARGV_CAPTURE="+argvCapture,
		"BODY_CAPTURE="+bodyCapture,
		"CONF_CAPTURE="+confCapture,
		"PATH_CAPTURE="+pathCapture,
		"ELASTIC_URL=http://127.0.0.1:9",
		"ELASTIC_PASSWORD="+bootstrap,
		"ELASTIC_APP_PASSWORD="+password,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out)
	}
	if strings.Contains(string(out), password) || strings.Contains(string(out), bootstrap) {
		t.Fatal("password printed by script")
	}
	argv, err := os.ReadFile(argvCapture)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(argv), password) || strings.Contains(string(argv), bootstrap) ||
		strings.Contains(string(argv), "elastic:") {
		t.Fatalf("secret in curl argv:\n%s", argv)
	}
	// Config carries the bootstrap credential, curl-escaped so it
	// unquotes byte-exact.
	conf, err := os.ReadFile(confCapture)
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Split(strings.TrimSpace(string(conf)), "\n")[0]
	quoted := strings.TrimPrefix(line, `user = "elastic:`)
	quoted = strings.TrimSuffix(quoted, `"`)
	unquoted, err := strconv.Unquote(`"` + quoted + `"`)
	if err != nil || unquoted != bootstrap {
		t.Fatalf("config credential not byte-exact: %q err=%v", unquoted, err)
	}
	// Bodies: role JSON first, user JSON second, password exact.
	data, err := os.ReadFile(bodyCapture)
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
	// Temp files were mode 600 and are gone after the script (trap).
	paths, err := os.ReadFile(pathCapture)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(paths)), "\n")
	for i := 0; i+1 < len(lines); i += 2 {
		if lines[i+1] != "600" {
			t.Fatalf("temp file %s mode %s, want 600", lines[i], lines[i+1])
		}
		if _, err := os.Stat(lines[i]); !os.IsNotExist(err) {
			t.Fatalf("temp file %s not cleaned up (err=%v)", lines[i], err)
		}
	}
}
