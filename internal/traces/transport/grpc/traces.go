package grpc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Export acknowledges receipt and discards the trace records.
func (s *Server) Export(context.Context, *v1.ExportTraceServiceRequest) (*v1.ExportTraceServiceResponse, error) {
	return &v1.ExportTraceServiceResponse{}, nil
}
