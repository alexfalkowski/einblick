package sql

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Reader executes a query on the live database or an existing transaction.
type Reader interface {
	QueryContext(ctx context.Context, statement string, args ...any) (*sql.Rows, error)
}

// InstanceIDs reads the signal's reporting IDs for the retained interval and resource selection.
func (s Statements) InstanceIDs(ctx context.Context, db Reader, start, end time.Time, resource ...any) ([]string, error) {
	bounds := []any{query.UnixNanoseconds(start).String(), query.UnixNanoseconds(end.Add(-time.Nanosecond.Duration())).String()}

	return QueryStrings(ctx, db, s.MustLookup("queries/service_instances.sql"), slices.Concat(bounds, resource)...)
}

// QueryStrings reads a single column of filter values in the order returned by the query.
func QueryStrings(ctx context.Context, db Reader, statement string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var values []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}

		values = append(values, value)
	}

	return values, rows.Err()
}
