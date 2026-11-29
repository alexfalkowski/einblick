package grpc

import (
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	v1 "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// Register attaches the standard OTLP metrics service to the configured server.
func Register(registrar grpc.ServiceRegistrar, server *Server) {
	v1.RegisterMetricsServiceServer(registrar, server)
}

// NewServer constructs the receipt-only metric receiver.
func NewServer() *Server {
	return &Server{}
}

// Server implements standard OTLP/gRPC metric receipt for local development.
// Successful exports acknowledge receipt and discard the records.
type Server struct {
	// UnimplementedMetricsServiceServer preserves upstream forward compatibility.
	v1.UnimplementedMetricsServiceServer
}
