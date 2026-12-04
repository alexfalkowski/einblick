package config

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/go-service/v3/config"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module decodes service configuration and projects shared and application settings.
var Module = signal.Module(
	services.Module,
	signal.Constructor(config.NewConfig[Config]),
	signal.Decorate(decorateConfig),
	signal.Constructor(healthConfig),
	signal.Constructor(duckdbConfig),
	signal.Constructor(queryConfig, query.NewAdmission),
	signal.Constructor(backupConfig),
	signal.Constructor(servicesConfig),
)
