package env

import (
	"os"
	"testing"
	"time"
)

func TestDurationFallsBackForInvalidOrNonPositiveValues(t *testing.T) {
	const key = "BASEPROG_TEST_DURATION"
	const fallback = 5 * time.Second
	for _, value := range []string{"not-a-duration", "0s", "-1s"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv(key, value)
			if got := Duration(key, fallback); got != fallback {
				t.Fatalf("Duration(%q) = %v, want fallback %v", value, got, fallback)
			}
		})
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

func TestIntReadsPositiveValuesAndFallsBack(t *testing.T) {
	const key = "BASEPROG_TEST_INT"
	for _, value := range []string{"bad", "0", "-1"} {
		t.Setenv(key, value)
		if got := Int(key, 7); got != 7 {
			t.Fatalf("Int(%q) = %d, want 7", value, got)
		}
	}
	t.Setenv(key, "12")
	if got := Int(key, 7); got != 12 {
		t.Fatalf("Int() = %d, want 12", got)
	}
}

// TestBoolAcceptsEveryParseBoolSpellingAndFallsBack. Bool deliberately has
// no "positive value only" filter of the kind Int/Duration apply: false is
// a real value a caller may be setting (CHART_RETAIN_ON_REPLACE=false),
// and treating it as "unset" would make the flag impossible to turn off
// once a config file turned it on.
func TestBoolAcceptsEveryParseBoolSpellingAndFallsBack(t *testing.T) {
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
	for _, v := range []string{"", "yes", "maybe"} {
		t.Setenv(key, v)
		if !Bool(key, true) {
			t.Errorf("Bool(%q) should have fallen back to the default", v)
		}
		if Bool(key, false) {
			t.Errorf("Bool(%q) should have fallen back to the default", v)
		}
	}
}
