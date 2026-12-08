package grpc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	logs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// NewServerOptions returns a gRPC tap option that suppresses request telemetry
// for marked OTLP self-exports to prevent feedback loops.
func NewServerOptions(name env.Name) []grpc.ServerOption {
	// The tap runs before OpenTelemetry records request telemetry.
	tap := grpc.InTapHandle(func(ctx context.Context, info *grpc.TapInfo) (context.Context, error) {
		return excludeSelfExport(ctx, info, name), nil
	})
	return []grpc.ServerOption{tap}
}

func excludeSelfExport(ctx context.Context, info *grpc.TapInfo, name env.Name) context.Context {
	var origin string
	switch info.FullMethodName {
	case logs.LogsService_Export_FullMethodName:
		origin = "log-origin"
	case metrics.MetricsService_Export_FullMethodName:
		origin = "metrics-origin"
	case v1.TraceService_Export_FullMethodName:
		origin = "trace-origin"
	default:
		return ctx
	}

	if slices.Contains(info.Header.Get(origin), name.String()) {
		return telemetry.WithRequestExcluded(ctx)
	}

	return ctx
}
