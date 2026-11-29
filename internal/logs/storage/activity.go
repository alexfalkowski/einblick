package storage

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	// activityBars is the display budget for a single series in the Logs panel.
	activityBars = 60
	day          = 24 * time.Hour
)

// Activity counts events in UTC-aligned time buckets.
type Activity struct {
	// Buckets cover the requested interval, including buckets with zero matches.
	Buckets []ActivityBucket

	// Interval is the full width before clipping the two edge buckets.
	Interval time.Duration
}

// ActivityBucket counts matching events in one part of the requested interval.
type ActivityBucket struct {
	// StartTime is the inclusive event-time bound.
	StartTime time.Time

	// EndTime is the exclusive event-time bound.
	EndTime time.Time

	// Count includes every matching record in the bucket.
	Count int64
}

func (r *repository) Activity(ctx context.Context, query Query) (*Activity, error) {
	if !strings.IsEmpty(query.PageToken) {
		return nil, ErrInvalidQuery
	}

	var activity *Activity
	err := r.search(ctx, query, func(ctx context.Context, query Query, retentionStart time.Time) error {
		var err error
		activity, err = r.readActivity(ctx, r.db, query, retentionStart)
		return err
	})
	if err != nil {
		return nil, err
	}
	return activity, nil
}

func (r *repository) ListWithActivity(ctx context.Context, query Query) (*Page, *Activity, error) {
	if !strings.IsEmpty(query.PageToken) {
		return nil, nil, ErrInvalidQuery
	}

	var page *Page
	var activity *Activity
	err := r.search(ctx, query, func(ctx context.Context, query Query, retentionStart time.Time) error {
		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		page, err = r.readPage(ctx, tx, query, retentionStart)
		if err != nil {
			return err
		}
		activity, err = r.readActivity(ctx, tx, query, retentionStart)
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

func (r *repository) readActivity(ctx context.Context, db logQueryer, query Query, retentionStart time.Time) (*Activity, error) {
	if query.StartTime.Before(retentionStart) {
		query.StartTime = retentionStart
	}
	span := time.Duration(query.EndTime.Sub(query.StartTime))
	width := activityWidth(span)
	origin := query.StartTime.Truncate(width.Duration())
	// A multi-day bucket can start before the Unix epoch. Anchor the unsigned
	// arithmetic at the query start and add its offset in the first bucket.
	offset := query.StartTime.Sub(origin)
	bucketArgs := []any{unixNanoseconds(query.StartTime).String(), int64(offset), int64(width)}
	statement, args := r.logStatement("queries/log_activity.sql", query, bucketArgs...)
	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	buckets := activityBuckets(query, origin, width)
	for rows.Next() {
		var index int
		var count int64
		if err := rows.Scan(&index, &count); err != nil {
			return nil, err
		}
		buckets[index].Count = count
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &Activity{Buckets: buckets, Interval: width}, nil
}

func activityBuckets(query Query, origin time.Time, width time.Duration) []ActivityBucket {
	buckets := make([]ActivityBucket, 0, activityBars)
	for start := origin; start.Before(query.EndTime); start = start.Add(width.Duration()) {
		var first time.Time
		if start.Before(query.StartTime) {
			first = query.StartTime
		} else {
			first = start
		}

		end := start.Add(width.Duration())

		var last time.Time
		if query.EndTime.Before(end) {
			last = query.EndTime
		} else {
			last = end
		}

		buckets = append(buckets, ActivityBucket{StartTime: first, EndTime: last})
	}
	return buckets
}

func activityWidth(span time.Duration) time.Duration {
	// Leave room for a clipped first bucket when the search starts between UTC boundaries.
	minimum := (span-1)/(activityBars-1) + 1
	for _, width := range []time.Duration{time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour, day} {
		if width >= minimum {
			return width
		}
	}
	return ((minimum-1)/day + 1) * day
}
