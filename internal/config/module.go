package config

import (
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module projects the shared settings supplied by the selected storage backend.
var Module = signal.Module(
	services.Module,
	signal.Constructor(newQueryTokenValidation),
	signal.Decorate(decorateConfig),
	signal.Constructor(healthConfig),
	signal.Constructor(queryConfig, query.NewAdmission),
	signal.Constructor(servicesConfig),
)
