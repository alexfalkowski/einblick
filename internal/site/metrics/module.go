package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the Metrics feature on the shared site.
var Module = signal.Module(
	controller.Module,
	route.Module,
)
