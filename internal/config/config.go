package config

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/backup"
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/health"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/go-service/v3/config"
)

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

	// Services configures the service selection and protocol panels in the browser.
	Services services.Config `yaml:"services,omitempty" json:"services,omitempty" toml:"services,omitempty" validate:"unique=ID,dive,required"`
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

func servicesConfig(cfg *Config) services.Config {
	return cfg.Services
}
