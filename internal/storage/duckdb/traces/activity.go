package traces

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

func (r *repository) Activity(ctx context.Context, search storage.Search) (*query.Activity, error) {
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

func (r *repository) ListWithActivity(ctx context.Context, s storage.Search) (*storage.TraceSummaries, *query.Activity, error) {
	if !strings.IsEmpty(s.PageToken) {
		return nil, nil, query.ErrInvalidQuery
	}
	q, err := r.summaryQuery(s)
	if err != nil {
		return nil, nil, err
	}

	var summaries *storage.TraceSummaries
	err = r.admission.Run(ctx, q.search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		q.activity = query.NewActivity(effectiveStart(q.search, cutoff), q.search.EndTime)
		var err error
		summaries, err = r.list(ctx, q, cutoff)
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return summaries, q.activity, nil
}

func (r *repository) readActivity(ctx context.Context, search storage.Search, cutoff time.Time) (*query.Activity, error) {
	activity := query.NewActivity(effectiveStart(search, cutoff), search.EndTime)
	statement, args := r.traceStatement("queries/trace_activity.sql", search, cutoff, sql.ActivityArguments(activity)...)

	rows, err := r.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := sql.ReadActivityCounts(activity, rows); err != nil {
		return nil, err
	}
	return activity, nil
}
