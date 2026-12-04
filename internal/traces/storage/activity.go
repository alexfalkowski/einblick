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
		buckets, err = r.readActivity(ctx, search, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return buckets, nil
}

func (r *repository) ListWithActivity(ctx context.Context, search Search) (*TraceSummaries, *query.Activity, error) {
	if !strings.IsEmpty(search.PageToken) {
		return nil, nil, query.ErrInvalidQuery
	}
	cursor, err := r.searchCursor(&search)
	if err != nil {
		return nil, nil, err
	}

	var summaries *TraceSummaries
	var activity *query.Activity
	err = r.admission.Run(ctx, search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		activity = query.NewActivity(search.effectiveStart(cutoff), search.EndTime)
		var err error
		summaries, err = r.list(ctx, search, cursor, cutoff, activity)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return summaries, activity, nil
}

func (r *repository) readActivity(ctx context.Context, search Search, cutoff time.Time) (*query.Activity, error) {
	activity := query.NewActivity(search.effectiveStart(cutoff), search.EndTime)
	statement, args := r.traceStatement("queries/trace_activity.sql", search, cutoff, activity.Arguments()...)

	rows, err := r.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := activity.ReadCounts(rows); err != nil {
		return nil, err
	}
	return activity, nil
}
