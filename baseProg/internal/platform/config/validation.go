package config

import (
	"log"
	"net/url"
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
	mustParseURL("NATS_URL", cfg.Infrastructure.NATS.URL, true)
	mustParseURL("REDIS_URL", cfg.Infrastructure.Redis.URL, false)
	mustParseURL("MONGO_URL", cfg.Infrastructure.Mongo.URL, false)
	if cfg.Infrastructure.Elasticsearch.Enabled {
		mustParseURL("ELASTICSEARCH_URL", cfg.Infrastructure.Elasticsearch.URL, false)
	}
}

// mustParseURL only checks the URL is well-formed enough to attempt a
// connection with — it does not require a scheme currently reachable
// from this process (NATS/Redis/Mongo are all allowed to be
// unreachable at startup; connecting is each client constructor's job,
// see clients.go). optional=true additionally allows an empty value
// (NATS is optional in this platform; Redis/Mongo/Elasticsearch are not
// — currency's Redis fatal-ness, for instance, is enforced by currency
// itself when it receives a nil injected client, not here).
func mustParseURL(name, raw string, optional bool) {
	if raw == "" {
		if optional {
			return
		}
		log.Fatalf("config: %s must not be empty", name)
	}
	if _, err := url.Parse(raw); err != nil {
		log.Fatalf("config: invalid %s %q: %v", name, raw, err)
	}
}
