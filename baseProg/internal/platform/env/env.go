// Package env is a tiny shared helper for reading typed env vars with a
// default. Every service reads its own settings straight from the
// environment (see internal/services/currency) instead of having them
// threaded through a shared config struct — this package is what keeps
// that pattern from being copy-pasted in every service.
package env

import (
	"log"
	"os"
	"strconv"
	"time"
)

func String(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Duration fails startup loudly on a present-but-invalid value
// (A2-P1-06): a typo'd env var must never silently become the
// default. Only the variable name is logged, never its value.
func Duration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			log.Fatalf("config: env %s is not a positive duration", key)
		}
		return d
	}
	return def
}

func Int(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			log.Fatalf("config: env %s is not a positive integer", key)
		}
		return n
	}
	return def
}

// Bool reads a flag, accepting everything strconv.ParseBool does
// ("1"/"t"/"true"/"0"/"f"/"false", any case). Unlike Int/Duration above it
// has no "positive value only" filter to apply: false is a real value a
// caller may legitimately be setting, so anything parseable wins over def.
func Bool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			log.Fatalf("config: env %s is not a boolean", key)
		}
		return b
	}
	return def
}
