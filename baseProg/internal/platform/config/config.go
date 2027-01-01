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

// ObservabilityConfig: Logging.Level is validated and applied in
// main (structured request-id logging); Metrics.Enabled=true fails
// startup loudly until a metrics system is actually wired, instead
// of being an inert flag (A2-P2-11).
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

// loadDotEnv parses KEY=VALUE lines (blank lines and # comments
// skipped, optional "export " prefix, inline # comment on unquoted
// values, single/double quoted values including multi-line double
// quotes, lines up to 1MiB) and applies them via os.Setenv without
// overwriting the real environment. A malformed line is a fatal
// startup error naming only the line number, never its content
// (A2-P2-15). Missing file is not an error.
func loadDotEnv(path string) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	if len(raw) > 4<<20 {
		log.Fatalf("config: .env file too large")
	}
	lines := strings.Split(string(raw), "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" || strings.ContainsAny(k, " \t") {
			log.Fatalf("config: .env line %d is malformed", i+1)
		}
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "\"") {
			for !(len(v) >= 2 && strings.HasSuffix(v, "\"")) && i+1 < len(lines) {
				i++
				v += "\n" + lines[i]
			}
			if len(v) < 2 || !strings.HasSuffix(v, "\"") {
				log.Fatalf("config: .env line %d has an unterminated quoted value", i+1)
			}
			v = v[1 : len(v)-1]
		} else if strings.HasPrefix(v, "'") && strings.HasSuffix(v, "'") && len(v) >= 2 {
			v = v[1 : len(v)-1]
		} else if idx := strings.Index(v, " #"); idx >= 0 {
			v = strings.TrimSpace(v[:idx])
		}
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
