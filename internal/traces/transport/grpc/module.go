package grpc

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the OTLP trace receiver and wires self-export exclusion.
var Module = signal.Module(
	signal.Constructor(NewServer, traceServerOptions),
	signal.Register(Register),
)
