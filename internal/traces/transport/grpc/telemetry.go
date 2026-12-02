package grpc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

func traceServerOptions(name env.Name) []grpc.ServerOption {
	// The tap runs before OpenTelemetry starts the gRPC server span.
	excludeSelfExport := func(ctx context.Context, info *grpc.TapInfo) (context.Context, error) {
		if info.FullMethodName != v1.TraceService_Export_FullMethodName {
			return ctx, nil
		}

		traceOrigins := info.Header.Get("trace-origin")
		if slices.Contains(traceOrigins, name.String()) {
			ctx = telemetry.WithRequestExcluded(ctx)
		}

		return ctx, nil
	}
	return []grpc.ServerOption{grpc.InTapHandle(excludeSelfExport)}
}
