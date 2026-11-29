package health

import "github.com/alexfalkowski/go-signal/v2"

// Module registers service health checks and HTTP and gRPC observers.
var Module = signal.Module(signal.Register(Register))
