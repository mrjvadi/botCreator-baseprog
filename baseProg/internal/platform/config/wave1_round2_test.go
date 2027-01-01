package config

import (
	"testing"
	"time"
)

// Round 2 (checkpoint 104): wave-1 services and the telegram
// queue default off until explicit provisioning, caps stay at
// the declared amounts, MXTimeout/CacheTTL are bounded, the
// links public domain is a bare public https domain, and the
// Bot API base passes the central host gate.
func TestWave1Round2DefaultsOff(t *testing.T) {
	cfg := Defaults()
	if cfg.Services.Toolkit.Enabled || cfg.Services.Validation.Enabled ||
		cfg.Services.Links.Enabled || cfg.Services.Telegram.QueueEnabled {
		t.Fatal("wave-1 service or telegram queue defaults on")
	}
	if err := validateWave1API(&cfg); err != nil {
		t.Fatalf("defaults fail wave-1 validation: %v", err)
	}
}

func TestWave1Round2CapsAndGates(t *testing.T) {
	bad := []struct {
		name   string
		mutate func(*Config)
	}{
		{"appeal 365d", func(c *Config) { c.Services.Validation.AppealRetentionDays = 365 }},
		{"stats 365d", func(c *Config) { c.Services.Links.StatsRetentionDays = 365 }},
		{"job 90d", func(c *Config) { c.Services.Telegram.JobRetentionDays = 90 }},
		{"threshold 100", func(c *Config) { c.Services.Links.AbuseReportThreshold = 100 }},
		{"links 1000000", func(c *Config) { c.Services.Links.MaxLinksPerOwner = 1000000 }},
		{"queue 1000000", func(c *Config) { c.Services.Telegram.MaxQueuePerOwner = 1000000 }},
		{"bots 0", func(c *Config) { c.Services.Telegram.MaxBotsPerOwner = 0 }},
		{"bots 1000000", func(c *Config) { c.Services.Telegram.MaxBotsPerOwner = 1000000 }},
		{"mx 1000h", func(c *Config) { c.Services.Validation.MXTimeout = 1000 * time.Hour }},
		{"mx negative", func(c *Config) { c.Services.Validation.MXTimeout = -time.Second }},
		{"cache 365d", func(c *Config) { c.Services.Validation.CacheTTL = 365 * 24 * time.Hour }},
		{"cache negative", func(c *Config) { c.Services.Validation.CacheTTL = -time.Second }},
		{"botapi evil https", func(c *Config) { c.Services.Telegram.APIBaseURL = "https://evil.example" }},
		{"botapi evil http", func(c *Config) { c.Services.Telegram.APIBaseURL = "http://evil.example:8080" }},
		{"botapi metadata ip", func(c *Config) { c.Services.Telegram.APIBaseURL = "http://169.254.169.254" }},
		{"botapi credential", func(c *Config) { c.Services.Telegram.APIBaseURL = "https://user:pass@api.telegram.org" }},
		{"warm evil", func(c *Config) { c.Services.Chart.WarmAPIBaseURL = "https://evil.example" }},
		{"links private ip", func(c *Config) { c.Services.Links.PublicBaseURL = "https://192.168.1.5" }},
		{"links path", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com/sub" }},
		{"links query", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com?x=1" }},
		{"links fragment", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com#x" }},
		{"links credential", func(c *Config) { c.Services.Links.PublicBaseURL = "https://user:pass@go.example.com" }},
		{"links port", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com:8443" }},
		{"links local", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.local" }},
	}
	for _, tc := range bad {
		cfg := Defaults()
		tc.mutate(&cfg)
		if err := validateWave1API(&cfg); err == nil {
			t.Errorf("%s accepted, want refusal", tc.name)
		}
	}
	good := []struct {
		name   string
		mutate func(*Config)
	}{
		{"botapi official", func(c *Config) { c.Services.Telegram.APIBaseURL = "https://api.telegram.org" }},
		{"botapi internal", func(c *Config) { c.Services.Telegram.APIBaseURL = "http://telegram-bot-api:8081" }},
		{"botapi loopback", func(c *Config) { c.Services.Telegram.APIBaseURL = "http://127.0.0.1:8081" }},
		{"links domain", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com" }},
		{"links domain slash", func(c *Config) { c.Services.Links.PublicBaseURL = "https://go.example.com/" }},
		{"mx 10s", func(c *Config) { c.Services.Validation.MXTimeout = 10 * time.Second }},
		{"cache 1h", func(c *Config) { c.Services.Validation.CacheTTL = time.Hour }},
		{"cache off", func(c *Config) { c.Services.Validation.CacheTTL = 0 }},
	}
	for _, tc := range good {
		cfg := Defaults()
		tc.mutate(&cfg)
		if err := validateWave1API(&cfg); err != nil {
			t.Errorf("%s refused: %v", tc.name, err)
		}
	}
}
