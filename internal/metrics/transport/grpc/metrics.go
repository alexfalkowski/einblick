package grpc

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	v1 "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// Export acknowledges accepted points after commit and reports permanent rejections.
func (s *Server) Export(ctx context.Context, req *v1.ExportMetricsServiceRequest) (*v1.ExportMetricsServiceResponse, error) {
	counts, err := s.repository.Add(ctx, req)
	if err != nil {
		return nil, grpc.ExportError(ctx, "metrics", err)
	}

	rejected := counts.Rejected()
	if rejected == 0 {
		return &v1.ExportMetricsServiceResponse{}, nil
	}

	message := pointRejectionMessage(counts)
	if counts.Stored+counts.Replayed == 0 {
		return nil, status.Error(codes.InvalidArgument, message)
	}

	return &v1.ExportMetricsServiceResponse{
		PartialSuccess: &v1.ExportMetricsPartialSuccess{
			RejectedDataPoints: int64(rejected),
			ErrorMessage:       message,
		},
	}, nil
}

func pointRejectionMessage(counts storage.PointCounts) string {
	var reasons []string
	if counts.Invalid > 0 {
		reasons = append(reasons, "Metric names, point timestamps and values must be valid.",
			"Sums and histograms must declare cumulative or delta temporality.")
	}
	if counts.Unsupported > 0 {
		reasons = append(reasons, "Exponential histograms and summaries are unsupported.")
	}
	if counts.Conflicting > 0 {
		reasons = append(reasons, "Point content differs from the retained point with the same stream and timestamps.")
	}
	return strings.Concat("metrics: ", strings.Join(" ", reasons...))
}
