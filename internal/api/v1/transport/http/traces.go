package http

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/go-service/v3/context"
)

// ListTraces delegates the typed request and maps failures to safe HTTP errors.
func (s *Server) ListTraces(ctx context.Context, req *v1.ListTracesRequest) (*v1.ListTracesResponse, error) {
	resp, err := s.traces.ListTraces(ctx, req)
	if err != nil {
		return nil, s.error(err)
	}
	return resp, nil
}

// GetTrace delegates the typed request and maps failures to safe HTTP errors.
func (s *Server) GetTrace(ctx context.Context, req *v1.GetTraceRequest) (*v1.GetTraceResponse, error) {
	resp, err := s.traces.GetTrace(ctx, req)
	if err != nil {
		return nil, s.error(err)
	}
	return resp, nil
}
