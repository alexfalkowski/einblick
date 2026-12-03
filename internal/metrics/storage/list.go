package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// ListQuery selects instruments from retained metrics.
type ListQuery struct {
	// Service selects an exact OTLP service.name when non-nil.
	Service *string

	// ServiceInstanceID selects an exact OTLP service.instance.id when non-nil.
	ServiceInstanceID *string

	// PageToken continues the listing with the same filters.
	PageToken string

	// PageSize limits a page. Zero uses the configured maximum.
	PageSize int
}

// MetricPage is a bounded page of observed instruments.
type MetricPage struct {
	// NextPageToken is empty at exhaustion.
	NextPageToken string

	// Metrics contains each matching instrument once.
	Metrics []Metric
}

func (r *repository) List(ctx context.Context, filters ListQuery) (*MetricPage, error) {
	if filters.PageSize < 0 {
		return nil, query.ErrInvalidQuery
	}

	token, size := filters.PageToken, r.pageSize(filters.PageSize)
	filters.PageToken, filters.PageSize = strings.Empty, 0

	cursor, err := newMetricCursor(filters, token)
	if err != nil {
		return nil, err
	}

	filters.PageSize = size

	var page *MetricPage
	err = r.admission.RunRetained(ctx, func(ctx context.Context, cutoff time.Time) error {
		var err error
		page, err = r.listMetrics(ctx, filters, cutoff, cursor)
		return err
	})
	return page, err
}

func (r *repository) listMetrics(ctx context.Context, filters ListQuery, cutoff time.Time, cursor metricCursor) (*MetricPage, error) {
	statement := r.statements.MustLookup("queries/list_metrics.sql")
	rows, err := r.db.QueryContext(ctx, statement, query.UnixNanoseconds(cutoff).String(),
		filters.Service, filters.ServiceInstanceID, cursor.after, filters.PageSize+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &MetricPage{}
	var key string
	for rows.Next() {
		if len(page.Metrics) == filters.PageSize {
			page.NextPageToken, err = cursor.token(key)
			return page, err
		}

		var metric Metric
		err := rows.Scan(&key, &metric.Service, &metric.ScopeName, &metric.ScopeVersion, &metric.Name,
			&metric.Unit, &metric.Kind, &metric.Temporality, &metric.Monotonic)
		if err != nil {
			return nil, err
		}

		page.Metrics = append(page.Metrics, metric)
	}

	return page, rows.Err()
}
