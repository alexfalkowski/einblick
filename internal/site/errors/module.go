package errors

import (
	"github.com/alexfalkowski/einblick/v3/internal/site/errors/route"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module installs the site's HTTP error views.
var Module = signal.Module(route.Module)
