package search

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Activity counts logs over the retained search interval without pagination.
func (r *Reader) Activity(ctx context.Context, filters storage.Query) (*query.Activity, error) {
	if !strings.IsEmpty(filters.PageToken) {
		return nil, query.ErrInvalidQuery
	}
	if err := filters.Prepare(r.config); err != nil {
		return nil, err
	}

	var activity *query.Activity
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		activity, err = r.activity(ctx, r.db, filters, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}

	return activity, nil
}

// ListWithActivity reads a result page and the activity for the entire search
// from a single DuckDB snapshot under one admission deadline.
func (r *Reader) ListWithActivity(ctx context.Context, filters storage.Query) (*storage.LogRecords, *query.Activity, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, nil, err
	}

	var (
		records  *storage.LogRecords
		activity *query.Activity
	)
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		records, err = r.records(ctx, tx, filters, cutoff)
		if err != nil {
			return err
		}

		activity, err = r.activity(ctx, tx, filters, cutoff)
		if err != nil {
			return err
		}

		return tx.Commit()
	})
	if err != nil {
		return nil, nil, err
	}

	return records, activity, nil
}

func (r *Reader) activity(ctx context.Context, db sql.Reader, filters storage.Query, cutoff time.Time) (*query.Activity, error) {
	if filters.StartTime.Before(cutoff) {
		filters.StartTime = cutoff
	}

	activity := query.NewActivity(filters.StartTime, filters.EndTime, 0)
	statement, args := r.logStatement("queries/log_activity.sql", filters, sql.ActivityArguments(activity)...)

	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := sql.ReadActivityCounts(activity, rows); err != nil {
		return nil, err
	}

	return activity, nil
}
