package grpc

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	v1 "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// Register attaches the standard OTLP metrics service to the configured server.
func Register(registrar grpc.ServiceRegistrar, server *Server) {
	v1.RegisterMetricsServiceServer(registrar, server)
}

// NewServer constructs the metric receiver over its repository.
func NewServer(repository storage.Repository) *Server {
	return &Server{repository: repository}
}

// Server implements standard OTLP/gRPC metric exports.
type Server struct {
	// UnimplementedMetricsServiceServer preserves upstream forward compatibility.
	v1.UnimplementedMetricsServiceServer

	// repository commits accepted metric points before an export is acknowledged.
	repository storage.Repository
}
