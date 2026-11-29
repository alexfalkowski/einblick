package grpc

import (
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Register attaches the standard OTLP traces service to the configured server.
func Register(registrar grpc.ServiceRegistrar, server *Server) {
	v1.RegisterTraceServiceServer(registrar, server)
}

// NewServer constructs the receipt-only trace receiver.
func NewServer() *Server {
	return &Server{}
}

// Server implements standard OTLP/gRPC trace receipt for local development.
// Successful exports acknowledge receipt and discard the records.
type Server struct {
	// UnimplementedTraceServiceServer preserves upstream forward compatibility.
	v1.UnimplementedTraceServiceServer
}
