package grpc

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the v1 query service on the shared gRPC server.
var Module = signal.Module(
	signal.Constructor(NewServer),
	signal.Register(Register),
)
