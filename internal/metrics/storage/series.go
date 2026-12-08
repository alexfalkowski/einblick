package storage

import (
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
)

// MetricQuery selects one instrument and calculation over an absolute range.
type MetricQuery struct {
	// StartTime is the inclusive collection-time lower bound.
	StartTime time.Time

	// EndTime is the exclusive collection-time upper bound.
	EndTime time.Time

	// ServiceInstanceID limits the query to one exact instance when supplied.
	ServiceInstanceID *string

	// PageToken continues the same query at the next series.
	PageToken string

	// Calculation applies to each returned time bucket.
	Calculation Calculation

	// Metric identifies what was observed by the exporter.
	Metric Metric

	// PageSize limits the number of distinct time series returned.
	PageSize int

	// Combine merges streams after calculating each stream's contribution.
	Combine bool
}

// MetricSeries contains calculated time series and the retention cutoff used for the query.
type MetricSeries struct {
	// RetentionStart is the cutoff used by the query.
	RetentionStart time.Time
	// NextPageToken is empty at exhaustion.
	NextPageToken string
	// Unit is shared by all returned observations.
	Unit string
	// Series carries each matching series or one combined result.
	Series []TimeSeries
}

// TimeSeries carries its original source context and chronological buckets.
type TimeSeries struct {
	// Resource preserves the OTLP resource header as Protobuf JSON for a per-series result.
	Resource []byte

	// Scope preserves the OTLP instrumentation scope header as Protobuf JSON for a per-series result.
	Scope []byte

	// Attributes identify the point's series within the source and instrument.
	Attributes []*common.KeyValue

	// Buckets include missing values so clients can see gaps.
	Buckets []MetricBucket
}

// MetricBucket is a UTC-aligned period with an observed or calculated result.
type MetricBucket struct {
	// StartTime is the inclusive beginning of the bucket.
	StartTime time.Time

	// EndTime is the exclusive end of the bucket.
	EndTime time.Time

	// IntValue preserves an exact OTLP integer observation.
	IntValue *int64

	// DoubleValue carries a floating-point observation or calculation.
	DoubleValue *float64

	// Percentiles are present for usable histogram distributions.
	Percentiles *HistogramPercentiles

	// Coverage distinguishes missing, stale and partial observations.
	Coverage Coverage
}

// HistogramPercentiles contains estimates in the instrument's unit.
type HistogramPercentiles struct {
	// P50 is the estimated median when available.
	P50 *float64
	// P95 is the estimated 95th percentile when available.
	P95 *float64
	// P99 is the estimated 99th percentile when available.
	P99 *float64
}

// IsEmpty reports whether all percentile estimates are absent.
func (p HistogramPercentiles) IsEmpty() bool {
	return p == HistogramPercentiles{}
}
