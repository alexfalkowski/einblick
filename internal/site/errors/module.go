package errors

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/errors/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the site's not-found handler.
var Module = signal.Module(route.Module)
