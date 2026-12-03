package grpc

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/go-service/v3/context"
)

// QueryMetrics delegates the typed metric series request and maps failures to safe errors.
func (s *Server) QueryMetrics(ctx context.Context, req *v1.QueryMetricsRequest) (*v1.QueryMetricsResponse, error) {
	resp, err := s.metrics.QueryMetrics(ctx, req)
	if err != nil {
		return nil, s.error(err)
	}
	return resp, nil
}

// ListMetrics delegates discovery and maps failures to safe errors.
func (s *Server) ListMetrics(ctx context.Context, req *v1.ListMetricsRequest) (*v1.ListMetricsResponse, error) {
	resp, err := s.metrics.ListMetrics(ctx, req)
	if err != nil {
		return nil, s.error(err)
	}
	return resp, nil
}
