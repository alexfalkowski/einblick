package grpc

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/permission"
	"github.com/alexfalkowski/go-service/v4/net/grpc"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	grpctoken "github.com/alexfalkowski/go-service/v4/transport/grpc/token"
	logs "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	trace "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// Register keeps internal queries and OTLP exports accessible when gRPC has no token verifier.
func Register(policy *grpc.MethodPolicy, verifiers grpctoken.VerifierMap) {
	if len(verifiers) == 0 {
		return
	}

	// Deny new query methods until they have an explicit permission.
	policy.SetServiceAuth(&v1.Service_ServiceDesc, auth.Opaque)
	policy.SetAuth(v1.Service_ListLogs_FullMethodName, auth.Opaque, permission.LogsRead)
	policy.SetAuth(v1.Service_ListTraces_FullMethodName, auth.Opaque, permission.TracesRead)
	policy.SetAuth(v1.Service_GetTrace_FullMethodName, auth.Opaque, permission.TracesRead)
	policy.SetAuth(v1.Service_ListMetrics_FullMethodName, auth.Opaque, permission.MetricsRead)
	policy.SetAuth(v1.Service_QueryMetrics_FullMethodName, auth.Opaque, permission.MetricsRead)

	policy.SetServiceAuth(&logs.LogsService_ServiceDesc, auth.Opaque, permission.LogsWrite)
	policy.SetServiceAuth(&metrics.MetricsService_ServiceDesc, auth.Opaque, permission.MetricsWrite)
	policy.SetServiceAuth(&trace.TraceService_ServiceDesc, auth.Opaque, permission.TracesWrite)
}
