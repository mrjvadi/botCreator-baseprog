// Package env is a tiny shared helper for reading typed env vars with a
// default. Every service reads its own settings straight from the
// environment (see internal/services/currency) instead of having them
// threaded through a shared config struct — this package is what keeps
// that pattern from being copy-pasted in every service.
package env

import (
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

func Duration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return def
}

func Int(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return def
}

// Bool reads a flag, accepting everything strconv.ParseBool does
// ("1"/"t"/"true"/"0"/"f"/"false", any case). Unlike Int/Duration above it
// has no "positive value only" filter to apply: false is a real value a
// caller may legitimately be setting, so anything parseable wins over def.
func Bool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}
