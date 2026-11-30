package grpc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/net/grpc/codes"
	"github.com/alexfalkowski/go-service/v3/net/grpc/status"
)

// ExportError maps cancellation, deadline and local write failures for an OTLP signal.
func ExportError(ctx context.Context, signal string, err error) error {
	if cause := ctx.Err(); cause != nil {
		err = cause
	}
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, signal+": export cancelled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, signal+": export deadline exceeded")
	default:
		return status.Error(codes.Unavailable, signal+": local commit unavailable; retry the export")
	}
}
