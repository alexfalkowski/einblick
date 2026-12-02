package config

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/backup"
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/health"
	"github.com/alexfalkowski/go-service/v3/config"
	"github.com/alexfalkowski/go-service/v3/slices"
)

// Services lists the configured OpenTelemetry service names in display order.
type Services []string

// Config for the service.
type Config struct {
	// Backup enables daily database snapshots in R2.
	Backup *backup.Config `yaml:"backup,omitempty" json:"backup,omitempty" toml:"backup,omitempty"`

	// Queries configures required server-side limits for local reads.
	Queries *query.Config `yaml:"queries,omitempty" json:"queries,omitempty" toml:"queries,omitempty" validate:"required"`

	// DuckDB configures the required local file and native engine resources.
	DuckDB *sql.Config `yaml:"duckdb,omitempty" json:"duckdb,omitempty" toml:"duckdb,omitempty" validate:"required"`

	// Health configures the required service health checks and observers.
	Health *health.Config `yaml:"health,omitempty" json:"health,omitempty" toml:"health,omitempty" validate:"required"`

	// Config contains the required shared transport and telemetry configuration.
	*config.Config `yaml:",inline" json:",inline" toml:",inline" validate:"required"`

	// Services lists the OpenTelemetry service names offered in the browser.
	Services Services `yaml:"services,omitempty" json:"services,omitempty" toml:"services,omitempty"`
}

func decorateConfig(cfg *Config) *config.Config {
	return cfg.Config
}

func healthConfig(cfg *Config) *health.Config {
	return cfg.Health
}

func duckdbConfig(cfg *Config) *sql.Config {
	return cfg.DuckDB
}

func queryConfig(cfg *Config) *query.Config {
	return cfg.Queries
}

func backupConfig(cfg *Config) *backup.Config {
	return cfg.Backup
}

func servicesConfig(cfg *Config) Services {
	services := slices.Clone(cfg.Services)
	slices.Sort(services)
	return services
}
