package traces

import (
	"github.com/alexfalkowski/einblick/v3/internal/site/traces/controller"
	"github.com/alexfalkowski/einblick/v3/internal/site/traces/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the Traces feature on the shared site.
var Module = signal.Module(
	controller.Module,
	route.Module,
)
