package config

import (
	"github.com/alexfalkowski/einblick/v2/internal/health"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/config"
)

// Config contains Einblick settings shared by all storage backends.
type Config struct {
	// Queries configures required server-side limits for local reads.
	Queries *query.Config `yaml:"queries,omitempty" json:"queries,omitempty" toml:"queries,omitempty" validate:"required"`

	// Health configures the required service health checks and observers.
	Health *health.Config `yaml:"health,omitempty" json:"health,omitempty" toml:"health,omitempty" validate:"required"`

	// Config requires opaque authentication for HTTP queries.
	*config.Config `yaml:",inline" json:",inline" toml:",inline" validate:"required,opaque_query_tokens"`

	// Services configures the service selection and protocol panels in the browser.
	Services services.Config `yaml:"services,omitempty" json:"services,omitempty" toml:"services,omitempty" validate:"unique=ID,dive,required"`
}

func decorateConfig(cfg *Config) *config.Config {
	return cfg.Config
}

func healthConfig(cfg *Config) *health.Config {
	return cfg.Health
}

func queryConfig(cfg *Config) *query.Config {
	return cfg.Queries
}

func servicesConfig(cfg *Config) services.Config {
	return cfg.Services
}
