package route

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the home route during site startup.
var Module = signal.Module(signal.Register(Register))
