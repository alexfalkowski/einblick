package storage

import (
	"github.com/alexfalkowski/go-service/v3/time"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
)

// ServiceMetrics contains server request, client and system measurements for one service.
type ServiceMetrics struct {
	// RetentionStart is the cutoff applied during query admission.
	RetentionStart time.Time
	// Runtime holds service-level or exact-instance runtime readings by instrument.
	Runtime map[string][]MetricBucket
	// Host contains host instrumentation readings when reported by the selected service.
	Host *HostMetrics
	// InstanceIDs lists reporting instance IDs independently of the selected instance.
	InstanceIDs []string
	// HTTP contains the aggregate HTTP server observations.
	HTTP []RequestBucket
	// GRPC contains the aggregate gRPC server observations.
	GRPC []RequestBucket
	// HTTPClient contains the aggregate outbound HTTP observations.
	HTTPClient []RequestBucket
	// GRPCClient contains the aggregate outbound gRPC observations.
	GRPCClient []RequestBucket
	// SQL contains the aggregate SQL driver observations.
	SQL ClientMetrics
	// Redis contains the aggregate Redis client observations.
	Redis ClientMetrics
	// Filesystems contains the observed filesystems by mountpoint.
	Filesystems []FilesystemSeries
}

// GoMemoryAllocationsName identifies the heap allocation counter that ServiceMetrics converts to a rate.
var GoMemoryAllocationsName = goconv.MemoryAllocations{}.Name()

// GoMemoryAllocatedName identifies the allocated bytes counter that ServiceMetrics converts to a rate.
var GoMemoryAllocatedName = goconv.MemoryAllocated{}.Name()

// GoGCPauseDurationName identifies the GC pause histogram that ServiceMetrics converts to p95.
var GoGCPauseDurationName = goconv.MemoryGCPauseDuration{}.Name()
