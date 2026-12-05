package grpc

import (
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/einblick/v2/internal/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
	"github.com/alexfalkowski/go-service/v3/strings"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Export acknowledges accepted spans after commit and reports permanent rejections.
func (s *Server) Export(ctx context.Context, req *v1.ExportTraceServiceRequest) (*v1.ExportTraceServiceResponse, error) {
	counts, err := s.repository.Add(ctx, req)
	if err != nil {
		return nil, grpc.ExportError(ctx, "traces", err)
	}

	rejected := counts.Rejected()
	if rejected == 0 {
		return &v1.ExportTraceServiceResponse{}, nil
	}
	message := spanRejectionMessage(counts)
	if counts.Stored+counts.Replayed == 0 {
		return nil, status.Error(codes.InvalidArgument, message)
	}

	response := &v1.ExportTraceServiceResponse{
		PartialSuccess: &v1.ExportTracePartialSuccess{
			RejectedSpans: int64(rejected),
			ErrorMessage:  message,
		},
	}

	return response, nil
}

func spanRejectionMessage(counts storage.SpanCounts) string {
	var reasons []string
	if counts.InvalidIDs > 0 {
		reasons = append(reasons,
			"Trace IDs must be 16 bytes and span IDs must be 8 bytes. Neither may be all zero.",
			"Parent span IDs must be empty or 8 bytes.")
	}
	if counts.InvalidTimestamps > 0 {
		reasons = append(reasons, "Start and end timestamps are required. End must be at or after start.")
	}
	if counts.Conflicting > 0 {
		reasons = append(reasons, "Span content differs from the retained span with the same trace and span IDs.")
	}
	return strings.Concat("traces: ", strings.Join(" ", reasons...))
}
