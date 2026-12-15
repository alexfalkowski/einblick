package version

import "github.com/alexfalkowski/go-signal/v2"

// Module binds the go-service version to the shared layout's serviceVersion function.
var Module = signal.Module(
	signal.Register(Register),
)
