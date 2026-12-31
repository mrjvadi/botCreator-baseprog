package config

import (
	"fmt"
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
	if err := validateRuntimeDBUser("MONGO_URL", cfg.Infrastructure.Mongo.URL); err != nil {
		log.Fatalf("config: %v", err)
	}
	// Currency source destinations (B2-P1-12 scheme part): https/wss
	// only, plaintext http/ws only to a private or loopback host
	// (mustParseURL enforces that). Empty stays allowed here; the
	// provider registry decides which sources actually run. The
	// coinmarketcap cost/quota cap remains open for the next cycle.
	cur := cfg.Services.Currency
	mustParseURL("TGJU_URL", cur.TGJUURL, true, "https", "http")
	mustParseURL("BITPIN_API_URL", cur.BitpinAPIURL, true, "https", "http")
	mustParseURL("ALANCHAND_GOLD_URL", cur.AlanchandGoldURL, true, "https", "http")
	mustParseURL("COINMARKETCAP_URL", cur.CoinMarketCapURL, true, "https", "http")
	mustParseURL("BIQUOTE_HUB_URL", cur.BiquoteHubURL, true, "https", "http")
	mustParseURL("WALLEX_WS_URL", cur.WallexWSURL, true, "wss", "ws")
	mustParseURL("TABDEAL_WS_URL", cur.TabdealWSURL, true, "wss", "ws")
	mustParseURL("BINANCE_WS_URL", cur.BinanceWSURL, true, "wss", "ws")
	mustParseURL("KRAKEN_WS_URL", cur.KrakenWSURL, true, "wss", "ws")
	mustParseURL("NOBITEX_WS_URL", cur.NobitexWSURL, true, "wss", "ws")
	if cfg.Infrastructure.Elasticsearch.Enabled {
		mustParseURL("ELASTICSEARCH_URL", cfg.Infrastructure.Elasticsearch.URL, false, "http", "https")
		if err := validateRuntimeDBUser("ELASTICSEARCH_URL", cfg.Infrastructure.Elasticsearch.URL); err != nil {
			log.Fatalf("config: %v", err)
		}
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
		u.Scheme == "http" || u.Scheme == "nats" || u.Scheme == "ws"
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

// validateRuntimeDBUser rejects a privileged database user as the
// runtime credential (LAW-BASEPROG-INTERNAL-11, A2-P1-19): the app
// connects as its least-privilege role user (baseprog-app), never
// as root/admin/elastic superuser. A URL without a user (local
// no-auth development) is left to the other checks.
func validateRuntimeDBUser(name, raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.User == nil {
		return nil
	}
	user := strings.ToLower(u.User.Username())
	if user == "elastic" || strings.Contains(user, "root") || user == "admin" {
		return fmt.Errorf("%s uses privileged database user %q; use the least-privilege app role", name, user)
	}
	return nil
}
