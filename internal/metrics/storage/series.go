package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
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

func (r *repository) Query(ctx context.Context, filters MetricQuery) (*MetricSeries, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return nil, err
	}

	if !filters.Metric.allows(filters.Calculation) || filters.PageSize < 0 {
		return nil, query.ErrInvalidQuery
	}

	if filters.Combine && !strings.IsEmpty(filters.PageToken) {
		return nil, query.ErrInvalidQuery
	}

	token, size := filters.PageToken, r.pageSize(filters.PageSize)
	filters.PageToken, filters.PageSize = strings.Empty, 0
	filters.StartTime, filters.EndTime = filters.StartTime.UTC(), filters.EndTime.UTC()

	cursor, err := newMetricCursor(filters, token)
	if err != nil {
		return nil, err
	}
	filters.PageSize = size

	var result *MetricSeries
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		result, err = r.queryMetric(ctx, filters, cutoff, cursor)
		return err
	})
	return result, err
}

func (r *repository) queryMetric(ctx context.Context, filters MetricQuery, cutoff time.Time, cursor metricCursor) (*MetricSeries, error) {
	start := filters.StartTime
	if cutoff.After(start) {
		start = cutoff
	}
	activity := query.NewActivity(start, filters.EndTime)
	last := query.UnixNanoseconds(filters.EndTime.Add(-time.Nanosecond.Duration())).String()
	args := activity.Arguments()

	metric := filters.Metric
	statement := r.statements.MustLookup("queries/series_points.sql")
	rows, err := r.db.QueryContext(ctx, statement, query.UnixNanoseconds(cutoff).String(), args[0], last, args[1], args[2],
		metric.Service, filters.ServiceInstanceID, metric.ScopeName, metric.ScopeVersion, metric.Name, metric.Unit, metric.Kind,
		int32(metric.Temporality), metric.Monotonic, filters.Calculation != LastValue, filters.Combine, cursor.after, filters.PageSize+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	series, key, err := readSeries(rows, filters, cutoff, activity.Buckets)
	if err != nil {
		return nil, err
	}

	result := &MetricSeries{RetentionStart: cutoff, Unit: metric.calculationUnit(filters.Calculation), Series: series}
	if !strings.IsEmpty(key) {
		result.NextPageToken, err = cursor.token(key)
	}
	return result, err
}

func readSeries(rows *sql.Rows, filters MetricQuery, cutoff time.Time, periods []query.ActivityBucket) ([]TimeSeries, string, error) {
	point, err := nextStoredPoint(rows, filters.Metric.Kind)
	if err != nil {
		return nil, strings.Empty, err
	}

	cutoffNS := query.UnixNanoseconds(cutoff).Uint64()
	totals := make([]bucketTotals, len(periods))
	var results []TimeSeries
	seriesCount := 0

	for point != nil {
		seriesCount++
		key := point.seriesKey
		series := point.timeSeries()
		var bucket seriesBucket
		var previous *storedPoint

		for point != nil && point.seriesKey == key {
			point.markGap(previous, filters.Calculation, periods, totals)
			bucket.addPoint(point, previous, cutoffNS, filters.Calculation, totals)
			previous = point

			point, err = nextStoredPoint(rows, filters.Metric.Kind)
			if err != nil {
				return nil, strings.Empty, err
			}
		}
		bucket.addTo(&totals[bucket.index], filters.Calculation)

		// A combined query emits its shared totals after the last series.
		if filters.Combine && point != nil {
			continue
		}
		series.Buckets = metricBuckets(totals, periods, filters, seriesCount)
		results = append(results, series)
		if point != nil && len(results) == filters.PageSize {
			return results, key, nil
		}
		clear(totals)
	}
	return results, strings.Empty, nil
}

func metricBuckets(totals []bucketTotals, periods []query.ActivityBucket, filters MetricQuery, seriesCount int) []MetricBucket {
	buckets := make([]MetricBucket, len(periods))
	for i, period := range periods {
		bucket := totals[i].bucket(filters.Calculation, period, filters.Combine)
		if filters.Combine && bucket.Coverage == Observed && totals[i].reportingSeries < seriesCount {
			bucket.Coverage = Partial
		}
		buckets[i] = bucket
	}
	return buckets
}
