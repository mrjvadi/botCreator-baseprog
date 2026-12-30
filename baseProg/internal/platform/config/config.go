// Package config is the platform's centralized, layered configuration
// system — see ARCHITECTURE.md for the full design and why this
// replaced the earlier "every service reads its own env" convention
// (plans/README.md records that reversal, dated, with its reasoning).
//
// Layering: Load() reads config/application.yaml (app/server/infra
// shape) + config/services/*.yaml (one per real service) +
// config/providers/*/providers.yaml (only for services with a real
// multi-provider registry need), applies env-var overrides on top
// (real env > .env > YAML default > Go code default — unchanged from
// before), validates, and returns one fully-populated Config that
// main.go injects into every service.
package config

import (
	"bufio"
	"log"
	"os"
	"strings"
)

// Role selects which parts of the binary this process runs — see Config.Role.
type Role string

const (
	RoleAll    Role = "all"    // agents + HTTP/NATS transports (default, single-process)
	RoleWorker Role = "worker" // agents only, no transports
	RoleAPI    Role = "api"    // HTTP/NATS transports only, no agents
)

type AppConfig struct {
	Name        string `yaml:"name"`
	Environment string `yaml:"environment"`
}

type ServerConfig struct {
	HTTPAddr string `yaml:"http_addr"`
	Role     Role   `yaml:"role"`
}

type NATSConfig struct {
	URL string `yaml:"url"`
}

type RedisConfig struct {
	URL string `yaml:"url"`
}

type MongoConfig struct {
	URL string `yaml:"url"`
}

type ElasticsearchConfig struct {
	Enabled bool   `yaml:"enabled"`
	URL     string `yaml:"url"`
}

// InfrastructureConfig is every shared backing store this platform
// actually runs. Deliberately no Postgres field: plans/README.md
// rejected it twice ("nothing in the current roadmap needs relational/
// transactional guarantees") — adding an unused block just because a
// design brief's example YAML has one would repeat exactly the mistake
// this repo's own ARCHITECTURE.md already argued against for
// ClickHouse/MinIO. If a real relational need ever appears, add it
// then, with justification, not preemptively.
type InfrastructureConfig struct {
	NATS          NATSConfig
	Redis         RedisConfig
	Mongo         MongoConfig
	Elasticsearch ElasticsearchConfig
}

type LoggingConfig struct {
	Level string `yaml:"level"`
}

type MetricsConfig struct {
	Enabled bool `yaml:"enabled"`
}

// ObservabilityConfig exists so the shape matches the platform's
// documented layering — Metrics.Enabled has no metrics system wired to
// it yet (go.mod's OpenTelemetry dependency is transitive/unused, see
// ARCHITECTURE.md); this field is inert until one is built, not a fake
// feature flag.
type ObservabilityConfig struct {
	Logging LoggingConfig
	Metrics MetricsConfig
}

// Config is the platform's one centralized configuration tree, built
// once in main.go via Load() and injected into every service.
type Config struct {
	App            AppConfig
	Server         ServerConfig
	Infrastructure InfrastructureConfig
	Services       ServicesConfig
	Providers      ProvidersConfig
	Observability  ObservabilityConfig
}

func parseRole(v string) Role {
	switch Role(v) {
	case RoleAll, RoleWorker, RoleAPI:
		return Role(v)
	default:
		log.Fatalf("config: invalid ROLE %q — must be %q, %q, or %q", v, RoleAll, RoleWorker, RoleAPI)
		return ""
	}
}

// loadDotEnv parses simple KEY=VALUE lines (blank lines and lines starting
// with # are skipped) and applies them via os.Setenv, without overwriting
// a variable that's already set in the real environment. Missing file is
// not an error — .env is optional. Unchanged from before this package's
// rewrite — still the first thing Load() does, still the mechanism every
// deployment's real secrets flow through.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
	_ = scanner.Err() // best-effort: a malformed .env just stops early, not fatal
}
