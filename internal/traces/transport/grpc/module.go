package grpc

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the OTLP trace receiver.
var Module = signal.Module(
	signal.Constructor(NewServer),
	signal.Register(Register),
)
