package config

import (
	"log"
	"net"
	"net/url"
	"strings"
)

// Validate runs structural, type-level checks common to the shape of
// this config (a URL parses, a duration/count is non-negative) — the
// kind of boilerplate every service used to hand-roll independently.
// Business-rule checks specific to one service's own semantics (e.g.
// music's "MUSIC_USER_AGENT is required when MUSIC_PROVIDER=musicbrainz"
// per MusicBrainz's ToS) deliberately stay as that service's own New()-
// time log.Fatalf, with its existing specific message — centralizing
// those here would leak one service's business rules into a shared
// validator that every other service pays the complexity cost of, for
// a message centralized validation can't produce as clearly anyway.
func Validate(cfg *Config) {
	mustParseURL("NATS_URL", cfg.Infrastructure.NATS.URL, true, "nats", "tls")
	mustParseURL("REDIS_URL", cfg.Infrastructure.Redis.URL, false, "redis", "rediss")
	mustParseURL("MONGO_URL", cfg.Infrastructure.Mongo.URL, false, "mongodb", "mongodb+srv")
	if cfg.Infrastructure.Elasticsearch.Enabled {
		mustParseURL("ELASTICSEARCH_URL", cfg.Infrastructure.Elasticsearch.URL, false, "http", "https")
	}
}

// mustParseURL checks scheme and host without ever logging the raw
// URL, which can carry credentials (A2-P1-04, A2-P1-18). Plaintext
// schemes are allowed only to loopback or a single-label private
// network hostname (the compose infra network); a public plaintext
// infrastructure endpoint is rejected at startup.
func mustParseURL(name, raw string, optional bool, schemes ...string) {
	if raw == "" {
		if optional {
			return
		}
		log.Fatalf("config: %s must not be empty", name)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		log.Fatalf("config: %s is not a valid URL with a host", name)
	}
	ok := false
	for _, scheme := range schemes {
		if u.Scheme == scheme {
			ok = true
		}
	}
	if !ok {
		log.Fatalf("config: %s scheme %q is not allowed", name, u.Scheme)
	}
	plaintext := u.Scheme == "redis" || u.Scheme == "mongodb" ||
		u.Scheme == "http" || u.Scheme == "nats"
	if plaintext && !isPrivateHost(u.Hostname()) {
		log.Fatalf("config: %s uses a plaintext scheme to a non-private host; use TLS", name)
	}
}

func isPrivateHost(host string) bool {
	if host == "localhost" || !strings.Contains(host, ".") {
		return true // loopback name or single-label private-network host
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast())
}
