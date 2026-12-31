package points

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Arguments formats the retention and bucket bounds for metric SQL queries.
func Arguments(w *series.Window) []any {
	args := duck.ActivityArguments(w.Activity)
	periods := w.Activity.Buckets
	last := periods[len(periods)-1].EndTime.Add(-time.Nanosecond.Duration())
	return []any{query.UnixNanoseconds(w.Cutoff).String(), args[0], query.UnixNanoseconds(last).String(), args[1], args[2]}
}

// Read consumes native series rows and returns the last key when another result remains.
func Read(rows *sql.Rows, w *series.Window, filters storage.MetricQuery) ([]storage.TimeSeries, string, error) {
	point, err := nextStoredPoint(rows, filters.Metric.Kind)
	if err != nil {
		return nil, strings.Empty, err
	}

	aggregation := series.NewAggregation(w, filters.Calculation)
	var results []storage.TimeSeries
	seriesCount := 0

	for point != nil {
		seriesCount++
		key := point.seriesKey
		result := point.timeSeries()
		var (
			bucket   series.Bucket
			previous *series.Point
		)

		for point != nil && point.seriesKey == key {
			bucket.AddPoint(&point.Point, previous, aggregation)
			previous = &point.Point

			point, err = nextStoredPoint(rows, filters.Metric.Kind)
			if err != nil {
				return nil, strings.Empty, err
			}
		}
		bucket.AddTo(aggregation)

		// A combined query emits its shared totals after the last series.
		if filters.Combine {
			if point != nil {
				continue
			}
			result.Buckets = aggregation.CombinedBuckets(seriesCount)
		} else {
			result.Buckets = aggregation.IndividualBuckets()
		}
		results = append(results, result)
		if point != nil && len(results) == filters.PageSize {
			return results, key, nil
		}
		aggregation.Reset()
	}
	return results, strings.Empty, nil
}
