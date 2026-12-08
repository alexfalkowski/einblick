package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Query(ctx context.Context, filters storage.MetricQuery) (*storage.MetricSeries, error) {
	cursor, err := r.seriesCursor(&filters)
	if err != nil {
		return nil, err
	}

	var result *storage.MetricSeries
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		window := newPointWindow(filters.StartTime, filters.EndTime, cutoff)
		metric := filters.Metric
		args := append(window.args(), metric.Service, filters.ServiceInstanceID, metric.ScopeName, metric.ScopeVersion,
			metric.Name, metric.Unit, metric.Kind, int32(metric.Temporality), metric.Monotonic,
			filters.Calculation != storage.LastValue, filters.Combine, cursor.after, filters.PageSize+1)
		rows, err := r.db.QueryContext(ctx, r.statements.MustLookup("queries/series_points.sql"), args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		series, key, err := window.readSeries(rows, filters)
		if err != nil {
			return err
		}
		result = &storage.MetricSeries{RetentionStart: cutoff, Unit: metric.CalculationUnit(filters.Calculation), Series: series}
		if !strings.IsEmpty(key) {
			result.NextPageToken, err = cursor.token(key)
		}
		return err
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (r *repository) seriesCursor(filters *storage.MetricQuery) (metricCursor, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return metricCursor{}, err
	}

	if !filters.Metric.Supports(filters.Calculation) || filters.PageSize < 0 {
		return metricCursor{}, query.ErrInvalidQuery
	}

	if filters.Combine && !strings.IsEmpty(filters.PageToken) {
		return metricCursor{}, query.ErrInvalidQuery
	}

	token, size := filters.PageToken, r.pageSize(filters.PageSize)
	filters.PageToken, filters.PageSize = strings.Empty, 0
	filters.StartTime, filters.EndTime = filters.StartTime.UTC(), filters.EndTime.UTC()

	cursor, err := newMetricCursor(*filters, token)
	filters.PageSize = size
	return cursor, err
}

// pointWindow bounds bucketed results while retaining earlier points for rate calculations.
type pointWindow struct {
	cutoff   time.Time
	activity *query.Activity
}

func newPointWindow(start, end, cutoff time.Time) *pointWindow {
	if cutoff.After(start) {
		start = cutoff
	}
	return &pointWindow{cutoff: cutoff, activity: query.NewActivity(start, end)}
}

func (w *pointWindow) args() []any {
	args := duck.ActivityArguments(w.activity)
	periods := w.activity.Buckets
	last := periods[len(periods)-1].EndTime.Add(-time.Nanosecond.Duration())
	return []any{query.UnixNanoseconds(w.cutoff).String(), args[0], query.UnixNanoseconds(last).String(), args[1], args[2]}
}

func (w *pointWindow) readSeries(rows *sql.Rows, filters storage.MetricQuery) ([]storage.TimeSeries, string, error) {
	point, err := nextStoredPoint(rows, filters.Metric.Kind)
	if err != nil {
		return nil, strings.Empty, err
	}

	aggregation := newBucketAggregation(w, filters.Calculation)
	var results []storage.TimeSeries
	seriesCount := 0

	for point != nil {
		seriesCount++
		key := point.seriesKey
		series := point.timeSeries()
		var bucket seriesBucket
		var previous *storedPoint

		for point != nil && point.seriesKey == key {
			bucket.addPoint(point, previous, aggregation)
			previous = point

			point, err = nextStoredPoint(rows, filters.Metric.Kind)
			if err != nil {
				return nil, strings.Empty, err
			}
		}
		bucket.addTo(aggregation)

		// A combined query emits its shared totals after the last series.
		if filters.Combine && point != nil {
			continue
		}
		series.Buckets = aggregation.buckets(filters.Combine, seriesCount)
		results = append(results, series)
		if point != nil && len(results) == filters.PageSize {
			return results, key, nil
		}
		clear(aggregation.totals)
	}
	return results, strings.Empty, nil
}
