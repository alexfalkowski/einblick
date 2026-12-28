package session

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/session/controller"
	"github.com/alexfalkowski/einblick/v2/internal/site/session/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the session actions on the shared site.
var Module = signal.Module(
	signal.Constructor(controller.NewSession),
	signal.Register(route.Register),
)
