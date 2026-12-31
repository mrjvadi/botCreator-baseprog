package config

import "testing"

// A2-P1-18/A2-P1-04: plaintext infrastructure URLs are allowed only
// to private hosts; scheme/host validation never needs the raw URL.
func TestPrivateHostClassification(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "dragonfly": true, "mongo": true,
		"127.0.0.1": true, "10.0.0.5": true, "192.168.1.2": true,
		"8.8.8.8": false, "db.example.com": false, "example.com": false,
	} {
		if got := isPrivateHost(host); got != want {
			t.Errorf("isPrivateHost(%q)=%v want %v", host, got, want)
		}
	}
}

// A2-P1-03: a Redis client is constructed even when the server is
// unreachable at startup, so it reconnects without a restart;
// readiness, not a nil client, reports the outage.
func TestRedisClientKeptWhenUnreachable(t *testing.T) {
	rdb := NewRedisClient(RedisConfig{URL: "redis://127.0.0.1:63999/0"})
	if rdb == nil {
		t.Fatal("redis client nilled on startup ping failure")
	}
	rdb.Close()
	if NewRedisClient(RedisConfig{URL: "://bad"}) != nil {
		t.Fatal("invalid REDIS_URL produced a client")
	}
}
