package config

import "time"

// RetryConfig is how many times, and with what base delay, a provider
// HTTP client retries a failed request (see internal/platform/httpclient).
// Zero-valued (MaxAttempts=0) is an unambiguous "no retry" — 4 of the 10
// services genuinely have no retry logic today and simply leave this
// field unused, rather than every service being forced to declare one.
type RetryConfig struct {
	MaxAttempts int           `yaml:"max_attempts"`
	BaseDelay   time.Duration `yaml:"base_delay"`
}

// CacheConfig is the shape every service's response/result cache uses.
// Several services hardcode their TTL as an untunable Go const today
// (by deliberate design, per their own code comments — the cache is a
// policy, not a knob) — CacheConfig still gives them this shape for
// consistency, but a hardcoded default doesn't obligate an operator to
// change it.
type CacheConfig struct {
	Enabled bool          `yaml:"enabled"`
	TTL     time.Duration `yaml:"ttl"`
}

// ServiceConfig is the behavior every service's own XConfig embeds via
// composition (not a giant shared struct — see each service's own
// config for what's actually unique to it). No WorkerConfig here: only
// currency has anything worker-pool-shaped, and that's already its
// provider registry's "enabled" field, not a pool size knob — adding an
// unused WorkerConfig to the other 9 services would be exactly the kind
// of "one giant struct with unused fields" the brief this was built
// from explicitly warns against.
type ServiceConfig struct {
	Enabled bool          `yaml:"enabled"`
	Timeout time.Duration `yaml:"timeout"`
	Retry   RetryConfig   `yaml:"retry"`
	Cache   CacheConfig   `yaml:"cache"`
}

// ProviderConfig is the shape every external-API provider's config
// embeds. HTTPProviderConfig/WebSocketProviderConfig add the connection
// detail each transport actually needs.
type ProviderConfig struct {
	Enabled bool          `yaml:"enabled"`
	Timeout time.Duration `yaml:"timeout"`
	Retry   RetryConfig   `yaml:"retry"`
}

type HTTPProviderConfig struct {
	ProviderConfig `yaml:",inline"`
	BaseURL        string `yaml:"base_url"`
	UserAgent      string `yaml:"user_agent,omitempty"`
}

type WebSocketProviderConfig struct {
	ProviderConfig `yaml:",inline"`
	URL            string        `yaml:"url"`
	ReconnectDelay time.Duration `yaml:"reconnect_delay"`
}
