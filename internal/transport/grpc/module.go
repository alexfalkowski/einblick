package grpc

import "github.com/alexfalkowski/go-signal/v2"

// Module provides the gRPC server option for excluding marked OTLP self-exports.
var Module = signal.Module(
	signal.Constructor(NewServerOptions),
)
