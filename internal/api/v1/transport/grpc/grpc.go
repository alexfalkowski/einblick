package grpc

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/logs"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/api/v1/traces"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
)

// Register adds the generated query contract to the shared gRPC server.
func Register(registrar grpc.ServiceRegistrar, server *Server) {
	v1.RegisterServiceServer(registrar, server)
}

// NewServer delegates query behavior to the shared versioned operation.
func NewServer(logs *logs.Service, traces *traces.Service, metrics *metrics.Service) *Server {
	return &Server{logs: logs, traces: traces, metrics: metrics}
}

// Server adapts the query operation to gRPC requests and status errors.
type Server struct {
	// UnimplementedServiceServer preserves generated forward compatibility.
	v1.UnimplementedServiceServer

	// logs serves committed log queries.
	logs *logs.Service

	// traces serves trace searches and retained trace lookups.
	traces *traces.Service

	// metrics serves instrument discovery and series queries.
	metrics *metrics.Service
}
