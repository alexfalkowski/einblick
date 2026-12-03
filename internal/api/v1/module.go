package v1

import (
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/logs"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/traces"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/transport/grpc"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/transport/http"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module registers the v1 query service with the shared gRPC and HTTP servers.
var Module = signal.Module(
	logs.Module,
	metrics.Module,
	traces.Module,
	signal.Constructor(grpc.NewServer),
	signal.Constructor(http.NewServer),
	signal.Register(grpc.Register),
	signal.Register(http.Register),
)
