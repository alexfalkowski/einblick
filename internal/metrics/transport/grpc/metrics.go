package grpc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	v1 "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// Export acknowledges receipt and discards the metric records.
func (s *Server) Export(context.Context, *v1.ExportMetricsServiceRequest) (*v1.ExportMetricsServiceResponse, error) {
	return &v1.ExportMetricsServiceResponse{}, nil
}
