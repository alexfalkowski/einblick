package sql

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Reader executes a query on the live database or an existing transaction.
type Reader interface {
	QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error)
}

// InstanceIDs reads the signal's reporting IDs for the retained interval and resource selection.
func (s Statements) InstanceIDs(ctx context.Context, db Reader, start, end time.Time, resource ...any) ([]string, error) {
	bounds := []any{query.UnixNanoseconds(start).String(), query.UnixNanoseconds(end.Add(-time.Nanosecond.Duration())).String()}

	rows, err := db.QueryContext(ctx, s.MustLookup("queries/service_instances.sql"), append(bounds, resource...)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}

		ids = append(ids, id)
	}

	return ids, rows.Err()
}
