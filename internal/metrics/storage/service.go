package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/go-service/v4/time"
)

// ServiceMetrics contains dashboard readings and deployments for one service.
type ServiceMetrics struct {
	// RetentionStart is the cutoff applied during query admission.
	RetentionStart time.Time
	// Runtime holds service-level or exact-instance runtime readings by instrument.
	Runtime map[string][]MetricBucket
	// Host contains host instrumentation readings when reported by the selected service.
	Host *HostMetrics
	// InstanceIDs lists reporting instance IDs independently of the selected instance.
	InstanceIDs []string
	// Deployments lists occurrence time, type, environment and artifact for the whole service in time order.
	Deployments []storage.Metadata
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

// HasReadings reports whether the dashboard has measurements to chart.
func (s *ServiceMetrics) HasReadings() bool {
	inbound := len(s.HTTP) > 0 || len(s.GRPC) > 0
	clients := len(s.HTTPClient) > 0 || len(s.GRPCClient) > 0
	databases := s.SQL.HasReadings() || s.Redis.HasReadings()
	system := len(s.Runtime) > 0 || len(s.Filesystems) > 0 || s.Host != nil
	return inbound || clients || databases || system
}
