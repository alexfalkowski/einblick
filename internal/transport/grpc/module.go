package grpc

import "github.com/alexfalkowski/go-signal/v2"

// Module configures internal gRPC access and excludes marked OTLP self-exports from telemetry.
var Module = signal.Module(
	signal.Constructor(NewServerOptions),
	signal.Register(Register),
)
