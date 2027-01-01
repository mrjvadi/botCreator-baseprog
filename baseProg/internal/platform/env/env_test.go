package env

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Invalid env values fail startup loudly (A2-P1-06), never silently
// become the default; the message names the variable, not its value.
func TestInvalidEnvValuesFailLoudly(t *testing.T) {
	if os.Getenv("BASEPROG_ENV_FATAL_CHILD") == "1" {
		switch os.Getenv("BASEPROG_ENV_FATAL_KIND") {
		case "duration":
			Duration("BASEPROG_TEST_DURATION", time.Second)
		case "int":
			Int("BASEPROG_TEST_INT", 7)
		case "bool":
			Bool("TEST_BOOL", true)
		}
		return
	}
	for _, tc := range []struct{ kind, key, value string }{
		{"duration", "BASEPROG_TEST_DURATION", "not-a-duration-secret"},
		{"duration", "BASEPROG_TEST_DURATION", "0s"},
		{"duration", "BASEPROG_TEST_DURATION", "-1s"},
		{"int", "BASEPROG_TEST_INT", "bad"},
		{"int", "BASEPROG_TEST_INT", "0"},
		{"bool", "TEST_BOOL", "maybe"},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=TestInvalidEnvValuesFailLoudly")
		cmd.Env = append(os.Environ(), "BASEPROG_ENV_FATAL_CHILD=1", "BASEPROG_ENV_FATAL_KIND="+tc.kind, tc.key+"="+tc.value)
		out, err := cmd.CombinedOutput()
		if err == nil {
			t.Fatalf("%s=%q: child succeeded, want fatal; out=%s", tc.key, tc.value, out)
		}
		if !strings.Contains(string(out), tc.key) || strings.Contains(string(out), "not-a-duration-secret") {
			t.Fatalf("%s=%q: fatal must name variable only, out=%s", tc.key, tc.value, out)
		}
	}
}

func TestDurationReadsPositiveValue(t *testing.T) {
	const key = "BASEPROG_TEST_DURATION"
	t.Setenv(key, "250ms")
	if got := Duration(key, time.Second); got != 250*time.Millisecond {
		t.Fatalf("Duration() = %v, want 250ms", got)
	}
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func TestIntReadsPositiveValues(t *testing.T) {
	const key = "BASEPROG_TEST_INT"
	t.Setenv(key, "12")
	if got := Int(key, 7); got != 12 {
		t.Fatalf("Int() = %d, want 12", got)
	}
}

// TestBoolAcceptsEveryParseBoolSpelling. Bool deliberately has
// no "positive value only" filter of the kind Int/Duration apply: false is
// a real value a caller may be setting (CHART_RETAIN_ON_REPLACE=false),
// and treating it as "unset" would make the flag impossible to turn off
// once a config file turned it on.
func TestBoolAcceptsEveryParseBoolSpelling(t *testing.T) {
	const key = "TEST_BOOL"
	for _, v := range []string{"1", "t", "T", "true", "TRUE", "True"} {
		t.Setenv(key, v)
		if !Bool(key, false) {
			t.Errorf("Bool(%q) = false, want true", v)
		}
	}
	for _, v := range []string{"0", "f", "F", "false", "FALSE", "False"} {
		t.Setenv(key, v)
		if Bool(key, true) {
			t.Errorf("Bool(%q) = true, want false", v)
		}
	}
	for _, v := range []string{""} {
		t.Setenv(key, v)
		if !Bool(key, true) {
			t.Errorf("Bool(%q) should have fallen back to the default", v)
		}
		if Bool(key, false) {
			t.Errorf("Bool(%q) should have fallen back to the default", v)
		}
	}
}
