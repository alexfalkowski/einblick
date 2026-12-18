package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/events/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs Events on the shared site.
var Module = signal.Module(
	signal.Constructor(controller.NewEvents),
	signal.Register(route.Register),
)
