package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) List(ctx context.Context, filters storage.ListQuery) (*storage.Instruments, error) {
	if filters.PageSize < 0 {
		return nil, query.ErrInvalidQuery
	}

	token, size := filters.PageToken, r.pageSize(filters.PageSize)
	filters.PageToken, filters.PageSize = strings.Empty, 0

	cursor, err := newMetricCursor(filters, token)
	if err != nil {
		return nil, err
	}

	var instruments *storage.Instruments
	err = r.admission.RunRetained(ctx, func(ctx context.Context, cutoff time.Time) error {
		statement := r.statements.MustLookup("queries/list_metrics.sql")
		rows, err := r.db.QueryContext(ctx, statement, query.UnixNanoseconds(cutoff).String(),
			filters.Service, filters.ServiceInstanceID, cursor.after, size+1)
		if err != nil {
			return err
		}
		defer rows.Close()

		instruments, err = readInstruments(rows, size, cursor)
		return err
	})
	if err != nil {
		return nil, err
	}

	return instruments, nil
}

func readInstruments(rows *sql.Rows, size int, cursor metricCursor) (*storage.Instruments, error) {
	instruments := &storage.Instruments{}
	var key string
	for rows.Next() {
		if len(instruments.Metrics) == size {
			token, err := cursor.token(key)
			instruments.NextPageToken = token
			return instruments, err
		}

		var metric storage.Metric
		err := rows.Scan(&key, &metric.Service, &metric.ScopeName, &metric.ScopeVersion, &metric.Name,
			&metric.Unit, &metric.Kind, &metric.Temporality, &metric.Monotonic)
		if err != nil {
			return nil, err
		}

		instruments.Metrics = append(instruments.Metrics, metric)
	}

	return instruments, rows.Err()
}
