package logs

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the Logs feature on the shared site.
var Module = signal.Module(
	controller.Module,
	route.Module,
)
