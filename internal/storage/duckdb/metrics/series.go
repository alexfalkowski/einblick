package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/points"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

func (r *repository) Query(ctx context.Context, filters storage.MetricQuery) (*storage.MetricSeries, error) {
	cursor, err := r.seriesCursor(&filters)
	if err != nil {
		return nil, err
	}

	var result *storage.MetricSeries
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		window := series.NewWindow(filters.StartTime, filters.EndTime, cutoff, 0)
		metric := filters.Metric
		args := append(points.Arguments(window), metric.Service, filters.ServiceInstanceID, metric.ScopeName, metric.ScopeVersion,
			metric.Name, metric.Unit, metric.Kind, int32(metric.Temporality), metric.Monotonic,
			filters.Calculation != storage.LastValue, filters.Combine, cursor.after, filters.PageSize+1)

		rows, err := r.db.QueryContext(ctx, r.statements.MustLookup("queries/series_points.sql"), args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		results, key, err := points.Read(rows, window, filters)
		if err != nil {
			return err
		}

		result = &storage.MetricSeries{RetentionStart: cutoff, Unit: metric.CalculationUnit(filters.Calculation), Series: results}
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
