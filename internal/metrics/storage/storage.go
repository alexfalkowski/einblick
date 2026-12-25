package storage

import (
	"github.com/alexfalkowski/go-service/v4/context"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// PointCounts describes committed and rejected points in an export.
type PointCounts struct {
	// Stored counts newly committed points.
	Stored int
	// Replayed counts identical points already in storage.
	Replayed int
	// Invalid counts points with invalid data, metadata or timestamps.
	Invalid int
	// Unsupported counts points of unsupported metric types.
	Unsupported int
	// Conflicting counts points that differ from a retained point at the same identity.
	Conflicting int
}

// IsEmpty reports whether all point counts are zero.
func (c PointCounts) IsEmpty() bool {
	return c == PointCounts{}
}

// Rejected returns the number of permanently rejected points.
func (c PointCounts) Rejected() int {
	return c.Invalid + c.Unsupported + c.Conflicting
}

// Repository commits and queries retained metric points.
type Repository interface {
	// Add commits accepted points before returning their counts.
	Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (PointCounts, error)

	// List discovers instruments with retained points.
	List(ctx context.Context, filters ListQuery) (*Instruments, error)

	// Query reads calculated time series for one native instrument.
	Query(ctx context.Context, filters MetricQuery) (*MetricSeries, error)

	// ServiceMetrics reads the dashboard's measurements and deployments in one admission.
	ServiceMetrics(ctx context.Context, filters ServiceQuery) (*ServiceMetrics, error)
}
