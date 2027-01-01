package config

import (
	"fmt"
	"log"
	"math"
	"net"
	"net/url"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	"baseprog/internal/platform/telegramapi"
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
	validateRanges(cfg)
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

// validateRanges is the central range/scheme/address gate (A2-P2-15):
// every numeric config field is bounded, the HTTP address parses as
// host:port, the log level is known, and metrics=true fails loudly
// until a metrics system exists (A2-P2-11) instead of being inert.
func validateRanges(cfg *Config) {
	if _, port, err := net.SplitHostPort(cfg.Server.HTTPAddr); err != nil {
		log.Fatalf("config: HTTP_ADDR is not a valid host:port address")
	} else if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		log.Fatalf("config: HTTP_ADDR port is out of range")
	}
	switch cfg.Observability.Logging.Level {
	case "debug", "info", "warn", "error", "":
	default:
		log.Fatalf("config: observability logging level is not debug/info/warn/error")
	}
	if cfg.Observability.Metrics.Enabled {
		log.Fatalf("config: observability metrics is enabled but no metrics system is wired; refusing to pretend")
	}
	chart := cfg.Services.Chart
	if chart.Workers < 0 || chart.Workers > 16 || chart.HotSetSize < 0 || chart.HotSetSize > 500 ||
		chart.Width < 0 || chart.Width > 4000 || chart.Height < 0 || chart.Height > 4000 {
		log.Fatalf("config: chart workers/hot_set_size/width/height out of range")
	}
	stt := cfg.Services.STT
	if stt.Engine != "tinyasr" && stt.Engine != "fake" {
		log.Fatalf("config: stt engine must be tinyasr or fake")
	}
	if err := validateSTTCaps(stt); err != nil {
		log.Fatalf("config: %v", err)
	}
	if stt.ModelSHA256 != "" && (len(stt.ModelSHA256) != 64 || !isHex(stt.ModelSHA256)) {
		log.Fatalf("config: stt model_sha256 must be a full 64-char hex SHA256")
	}
	if err := validateWave1API(cfg); err != nil {
		log.Fatalf("config: %v", err)
	}
	cdn := cfg.Services.CDN
	if cdn.MaxUploadMB < 0 || cdn.MaxUploadMB > 1900 || cdn.OwnerQuotaMB < 0 || cdn.OwnerQuotaMB > 1900 {
		log.Fatalf("config: cdn max_upload_mb/owner_quota_mb out of range for the 2000000000 byte disk cap")
	}
	walkRanges(reflect.ValueOf(cfg).Elem(), "config")
}

// validateSTTCaps enforces the hard caps of LAW-BASEPROG-STT-05/08:
// workers at most the real core count, queue at most 64, per-instance
// at most 4. Above a cap is a config error, never a silent larger
// pool; the stt service also clamps explicitly as defense in depth.
func validateSTTCaps(stt STTConfig) error {
	if stt.Workers < 0 || stt.Workers > runtime.GOMAXPROCS(0) || stt.QueueSize < 0 || stt.QueueSize > 64 ||
		stt.PerInstanceConcurrency < 0 || stt.PerInstanceConcurrency > 4 {
		return fmt.Errorf("stt workers/queue_size/per_instance_concurrency above hard caps (workers<=cores queue<=64 per_instance<=4)")
	}
	return nil
}

func walkRanges(v reflect.Value, path string) {
	switch v.Kind() {
	case reflect.Struct:
		typ := v.Type()
		for i := 0; i < v.NumField(); i++ {
			if typ.Field(i).PkgPath != "" {
				continue
			}
			walkRanges(v.Field(i), path+"."+typ.Field(i).Name)
		}
	case reflect.Int, reflect.Int64:
		if v.Type() == reflect.TypeOf(time.Duration(0)) {
			if v.Int() < 0 || v.Int() > int64(30*24*time.Hour) {
				log.Fatalf("config: %s duration out of range", path)
			}
			return
		}
		if v.Int() < 0 || v.Int() > 10000000 {
			log.Fatalf("config: %s integer out of range", path)
		}
	case reflect.Float64:
		if math.IsNaN(v.Float()) || math.IsInf(v.Float(), 0) {
			log.Fatalf("config: %s is not finite", path)
		}
	case reflect.Slice, reflect.Array:
		if v.Len() > 10000 {
			log.Fatalf("config: %s list too large", path)
		}
		for i := 0; i < v.Len(); i++ {
			walkRanges(v.Index(i), path)
		}
	}
}

func isHex(v string) bool {
	for _, r := range v {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return v != ""
}

// ValidPublicBaseURL is the links public-domain gate
// (LAW-BASEPROG-API-08 round 2): exactly https on a public
// domain name, with no credentials, IP literal, private or
// local host, path, query, fragment or non-443 port. The links
// service re-checks it at construction and treats an invalid
// value as not configured, never fabricating a short_url.
func ValidPublicBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" ||
		u.User != nil || u.Opaque != "" || u.RawQuery != "" ||
		u.ForceQuery || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") {
		return false
	}
	if u.Port() != "" && u.Port() != "443" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if net.ParseIP(host) != nil || !strings.Contains(host, ".") ||
		strings.HasSuffix(host, ".") || host == "localhost" ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") ||
		len(host) > 253 {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 ||
			strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// validateWave1API enforces the hard caps of the wave-1 API
// services (LAW-BASEPROG-API-06/07/08/16, round 2): caps stay at
// the declared amounts, never wider; the links public base is a
// public https domain without path/query/fragment; validation
// MXTimeout/CacheTTL and CIDR lists are bounded; and the
// telegram Bot API base passes the one central host gate
// (exactly https://api.telegram.org or a registered internal
// http host) so consumer tokens never reach an arbitrary host.
func validateWave1API(cfg *Config) error {
	caps := map[string]struct{ value, max int64 }{
		"toolkit.daily_unit_cap":    {cfg.Services.Toolkit.DailyUnitCap, 100000},
		"validation.daily_unit_cap": {cfg.Services.Validation.DailyUnitCap, 10000},
		"links.daily_unit_cap":      {cfg.Services.Links.DailyUnitCap, 10000},
		"telegram.daily_unit_cap":   {cfg.Services.Telegram.DailyUnitCap, 100000},
	}
	for name, cap := range caps {
		if cap.value <= 0 || cap.value > cap.max {
			return fmt.Errorf("%s must be between 1 and %d, never unlimited", name, cap.max)
		}
	}
	li := cfg.Services.Links
	if li.MaxLinksPerOwner <= 0 || li.MaxLinksPerOwner > 10000 ||
		li.StatsRetentionDays <= 0 || li.StatsRetentionDays > 90 ||
		li.AbuseReportThreshold <= 0 || li.AbuseReportThreshold > 3 {
		return fmt.Errorf("links max_links_per_owner/stats_retention_days/abuse_report_threshold out of declared range")
	}
	if li.PublicBaseURL != "" && !ValidPublicBaseURL(li.PublicBaseURL) {
		return fmt.Errorf("links public_base_url must be https on a public domain without credentials, IP, path, query, fragment or non-443 port")
	}
	va := cfg.Services.Validation
	if va.AppealRetentionDays <= 0 || va.AppealRetentionDays > 90 {
		return fmt.Errorf("validation appeal_retention_days out of declared range")
	}
	if va.MXTimeout <= 0 || va.MXTimeout > 10*time.Second ||
		va.CacheTTL < 0 || va.CacheTTL > time.Hour {
		return fmt.Errorf("validation mx_timeout must be within 10s and cache_ttl within 1h")
	}
	for name, nets := range map[string][]string{
		"vpn_networks": va.VPNNetworks, "proxy_networks": va.ProxyNetworks,
		"datacenter_networks": va.DatacenterNetworks,
	} {
		if len(nets) > 1000 {
			return fmt.Errorf("validation %s list too large", name)
		}
		for _, n := range nets {
			if _, _, err := net.ParseCIDR(n); err != nil {
				return fmt.Errorf("validation %s contains an invalid CIDR", name)
			}
		}
	}
	tg := cfg.Services.Telegram
	if tg.SenderMode != "botapi" && tg.SenderMode != "fake" {
		return fmt.Errorf("telegram sender_mode must be botapi or fake")
	}
	if tg.APIBaseURL != "" && !telegramapi.ValidBaseURL(tg.APIBaseURL) {
		return fmt.Errorf("telegram api_base_url refused by bot api host gate")
	}
	if cfg.Services.Chart.WarmAPIBaseURL != "" &&
		!telegramapi.ValidBaseURL(cfg.Services.Chart.WarmAPIBaseURL) {
		return fmt.Errorf("chart warm_api_base_url refused by bot api host gate")
	}
	if tg.DailyStarCapMilli < 0 || tg.DailyStarCapMilli > 100000 ||
		tg.MaxQueuePerOwner <= 0 || tg.MaxQueuePerOwner > 10000 ||
		tg.MaxBotsPerOwner <= 0 || tg.MaxBotsPerOwner > 100 ||
		tg.JobRetentionDays <= 0 || tg.JobRetentionDays > 7 {
		return fmt.Errorf("telegram daily_star_cap_milli/max_queue_per_owner/max_bots_per_owner/job_retention_days out of declared range")
	}
	return nil
}
