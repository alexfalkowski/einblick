package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage/internal/ingest"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// PointCounts describes committed and rejected points in an export.
type PointCounts ingest.Counts

// IsEmpty reports whether all point counts are zero.
func (c PointCounts) IsEmpty() bool {
	return c == PointCounts{}
}

// Rejected returns the number of permanently rejected points.
func (c PointCounts) Rejected() int {
	return c.Invalid + c.Unsupported + c.Conflicting
}

// Repository commits, queries and expires points in the live database.
type Repository interface {
	// Add commits accepted points before returning their counts.
	Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (PointCounts, error)

	// List discovers instruments with retained points.
	List(ctx context.Context, filters ListQuery) (*Instruments, error)

	// Query reads calculated time series for one native instrument.
	Query(ctx context.Context, filters MetricQuery) (*MetricSeries, error)

	// ServiceMetrics reads server, database client and runtime measurements in one admission.
	ServiceMetrics(ctx context.Context, filters ServiceQuery) (*ServiceMetrics, error)

	// Expire removes old points covered by a verified snapshot. An empty path
	// selects local-only expiration by event time.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}
