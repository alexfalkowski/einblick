package http

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the signed deployment event receiver.
var Module = signal.Module(
	signal.Constructor(NewServer),
	signal.Register(Register),
)
