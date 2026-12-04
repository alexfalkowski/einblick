package http

import "github.com/alexfalkowski/go-signal/v2"

// Module registers the v1 query methods on the shared HTTP RPC server.
var Module = signal.Module(
	signal.Constructor(NewServer),
	signal.Register(Register),
)
