package route

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the not-found handler during site startup.
var Module = signal.Module(signal.Register(Register))
