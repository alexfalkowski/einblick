package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Activity(ctx context.Context, search Search) (*query.Activity, error) {
	if !strings.IsEmpty(search.PageToken) {
		return nil, query.ErrInvalidQuery
	}
	if err := r.prepareSearch(&search); err != nil {
		return nil, err
	}

	var buckets *query.Activity
	err := r.admission.Run(ctx, search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		buckets, err = r.readActivity(ctx, r.db, search, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return buckets, nil
}

func (r *repository) ListWithActivity(ctx context.Context, search Search) (*Page, *query.Activity, error) {
	if !strings.IsEmpty(search.PageToken) {
		return nil, nil, query.ErrInvalidQuery
	}
	cursor, err := r.searchCursor(&search)
	if err != nil {
		return nil, nil, err
	}

	var page *Page
	var activity *query.Activity
	err = r.admission.Run(ctx, search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		page, err = r.list(ctx, tx, search, cursor, cutoff)
		if err != nil {
			return err
		}

		activity, err = r.readActivity(ctx, tx, search, cutoff)
		if err != nil {
			return err
		}

		return tx.Commit()
	})
	if err != nil {
		return nil, nil, err
	}
	return page, activity, nil
}

func (r *repository) readActivity(ctx context.Context, db traceQueryer, search Search, cutoff time.Time) (*query.Activity, error) {
	start := search.StartTime
	if cutoff.After(start) {
		start = cutoff
	}

	activity := query.NewActivity(start, search.EndTime)
	statement, args := r.traceStatement("queries/trace_activity.sql", search, cutoff, activity.Arguments()...)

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
