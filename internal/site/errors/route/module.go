package route

import "github.com/alexfalkowski/go-signal/v2"

// Module registers HTTP error views during site startup.
var Module = signal.Module(signal.Register(Register))
