package grpc

import (
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Register attaches the standard OTLP traces service to the configured server.
// Exports skip request telemetry so a local exporter cannot trace its own intake.
func Register(registrar grpc.ServiceRegistrar, server *Server, filter *telemetry.RequestFilter) {
	v1.RegisterTraceServiceServer(registrar, server)
	filter.Exclude(func(req telemetry.Request) bool {
		return req.FullMethod == v1.TraceService_Export_FullMethodName
	})
}

// NewServer constructs the trace receiver over the composed repository.
func NewServer(repository storage.Repository) *Server {
	return &Server{repository: repository}
}

// Server implements commit-backed OTLP/gRPC trace exports.
type Server struct {
	// UnimplementedTraceServiceServer preserves upstream forward compatibility.
	v1.UnimplementedTraceServiceServer
	repository storage.Repository
}
