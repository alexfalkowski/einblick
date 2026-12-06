package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Activity(ctx context.Context, filters Query) (*query.Activity, error) {
	if !strings.IsEmpty(filters.PageToken) {
		return nil, query.ErrInvalidQuery
	}

	var activity *query.Activity
	err := r.search(ctx, filters, func(ctx context.Context, filters Query, retentionStart time.Time) error {
		var err error
		activity, err = r.readActivity(ctx, r.db, filters, retentionStart)
		return err
	})
	if err != nil {
		return nil, err
	}

	return activity, nil
}

func (r *repository) ListWithActivity(ctx context.Context, filters Query) (*LogRecords, *query.Activity, error) {
	if !strings.IsEmpty(filters.PageToken) {
		return nil, nil, query.ErrInvalidQuery
	}

	var records *LogRecords
	var activity *query.Activity
	err := r.search(ctx, filters, func(ctx context.Context, filters Query, retentionStart time.Time) error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		records, err = r.readRecords(ctx, tx, filters, retentionStart)
		if err != nil {
			return err
		}

		activity, err = r.readActivity(ctx, tx, filters, retentionStart)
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

func (r *repository) readActivity(ctx context.Context, db query.Reader, filters Query, retentionStart time.Time) (*query.Activity, error) {
	if filters.StartTime.Before(retentionStart) {
		filters.StartTime = retentionStart
	}

	activity := query.NewActivity(filters.StartTime, filters.EndTime)
	statement, args := r.logStatement("queries/log_activity.sql", filters, activity.Arguments()...)

	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := activity.ReadCounts(rows); err != nil {
		return nil, err
	}

	return activity, nil
}
