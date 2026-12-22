package series

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Window bounds bucketed results while retaining earlier points for rate calculations.
type Window struct {
	cutoff   time.Time
	activity *query.Activity
}

// NewWindow clips the range to retention and aligns buckets to at least the
// supplied reporting interval. Zero keeps the standard range resolution.
func NewWindow(start, end, cutoff time.Time, interval time.Duration) *Window {
	if cutoff.After(start) {
		start = cutoff
	}
	return &Window{cutoff: cutoff, activity: query.NewActivity(start, end, interval)}
}

// Periods returns the aligned buckets in chronological order.
func (w *Window) Periods() []query.ActivityBucket {
	return w.activity.Buckets
}

// CutoffNS returns the retention cutoff in Unix nanoseconds.
func (w *Window) CutoffNS() uint64 {
	return query.UnixNanoseconds(w.cutoff).Uint64()
}

// Arguments formats the retention and bucket bounds for metric SQL queries.
func (w *Window) Arguments() []any {
	args := duck.ActivityArguments(w.activity)
	periods := w.activity.Buckets
	last := periods[len(periods)-1].EndTime.Add(-time.Nanosecond.Duration())
	return []any{query.UnixNanoseconds(w.cutoff).String(), args[0], query.UnixNanoseconds(last).String(), args[1], args[2]}
}

// Read consumes native series rows and returns the last key when another result remains.
func (w *Window) Read(rows *sql.Rows, filters storage.MetricQuery) ([]storage.TimeSeries, string, error) {
	point, err := nextStoredPoint(rows, filters.Metric.Kind)
	if err != nil {
		return nil, strings.Empty, err
	}

	aggregation := NewAggregation(w, filters.Calculation)
	var results []storage.TimeSeries
	seriesCount := 0

	for point != nil {
		seriesCount++
		key := point.SeriesKey
		series := point.timeSeries()
		var (
			bucket   Bucket
			previous *Point
		)

		for point != nil && point.SeriesKey == key {
			bucket.AddPoint(point, previous, aggregation)
			previous = point

			point, err = nextStoredPoint(rows, filters.Metric.Kind)
			if err != nil {
				return nil, strings.Empty, err
			}
		}
		bucket.AddTo(aggregation)

		// A combined query emits its shared totals after the last series.
		if filters.Combine && point != nil {
			continue
		}
		series.Buckets = aggregation.Buckets(filters.Combine, seriesCount)
		results = append(results, series)
		if point != nil && len(results) == filters.PageSize {
			return results, key, nil
		}
		clear(aggregation.totals)
	}
	return results, strings.Empty, nil
}
