package grpc

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/go-service/v3/net/grpc"
	"github.com/alexfalkowski/go-service/v3/transport/grpc/token"
	logs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	trace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Register keeps internal queries and OTLP exports accessible when gRPC has no token verifier.
func Register(policy *grpc.MethodPolicy, verifier token.Verifier) {
	// The HTTP access controller also runs on gRPC, even without a gRPC token verifier.
	if verifier != nil {
		return
	}

	policy.AllowUnauthenticatedService(&v1.Service_ServiceDesc)
	policy.AllowUnauthenticatedService(&logs.LogsService_ServiceDesc)
	policy.AllowUnauthenticatedService(&metrics.MetricsService_ServiceDesc)
	policy.AllowUnauthenticatedService(&trace.TraceService_ServiceDesc)
}
