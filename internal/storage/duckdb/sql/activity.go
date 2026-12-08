package sql

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

// ActivityArguments binds the effective start, offset within its first bucket and bucket width to SQL.
func ActivityArguments(a *query.Activity) []any {
	start := a.Buckets[0].StartTime
	offset := start.Sub(start.Truncate(a.Interval.Duration()))
	return []any{query.UnixNanoseconds(start).String(), int64(offset), int64(a.Interval)}
}

// ReadActivityCounts fills the indexed buckets returned by a grouped activity query.
func ReadActivityCounts(a *query.Activity, rows *sql.Rows) error {
	for rows.Next() {
		var (
			index int
			count int64
		)

		if err := rows.Scan(&index, &count); err != nil {
			return err
		}

		a.Buckets[index].Count = count
	}

	return rows.Err()
}
