package duckdb

import (
	"github.com/alexfalkowski/einblick/v2/internal/config"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/backup"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
)

// Config combines the shared service settings with DuckDB's storage settings.
type Config struct {
	// DuckDB configures the persistent file and native engine resources.
	DuckDB *sql.Config `yaml:"duckdb,omitempty" json:"duckdb,omitempty" toml:"duckdb,omitempty" validate:"required"`
	// Backup enables daily database snapshots in R2.
	Backup *backup.Config `yaml:"backup,omitempty" json:"backup,omitempty" toml:"backup,omitempty"`

	// Config holds the service settings shared by all storage backends.
	*config.Config `yaml:",inline" json:",inline" toml:",inline" validate:"required"`
}

func serviceConfig(cfg *Config) *config.Config {
	return cfg.Config
}

func databaseConfig(cfg *Config) *sql.Config {
	return cfg.DuckDB
}

func backupConfig(cfg *Config) *backup.Config {
	return cfg.Backup
}
