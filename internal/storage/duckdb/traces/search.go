package traces

import (
	"strconv"

	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

func (r *repository) List(ctx context.Context, search storage.Search) (*storage.TraceSummaries, error) {
	q, err := r.summaryQuery(search)
	if err != nil {
		return nil, err
	}

	var summaries *storage.TraceSummaries
	err = r.admission.Run(ctx, q.search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		summaries, err = r.list(ctx, q, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return summaries, nil
}

type summaryQuery struct {
	cursor   *query.Cursor
	activity *query.Activity
	search   storage.Search
}

func (r *repository) summaryQuery(search storage.Search) (*summaryQuery, error) {
	if err := r.prepareSearch(&search); err != nil {
		return nil, err
	}

	token := search.PageToken
	search.PageToken = strings.Empty
	cursor, err := query.NewCursor(search, token, search.EndTime)
	if err != nil {
		return nil, err
	}
	return &summaryQuery{search: search, cursor: cursor}, nil
}

func (r *repository) prepareSearch(search *storage.Search) error {
	if !query.IsProtocolValid(search.Protocol) {
		return query.ErrInvalidQuery
	}
	if !strings.IsEmpty(search.Status) {
		if _, known := trace.Status_StatusCode_value[search.Status]; !known {
			return query.ErrInvalidQuery
		}
	}
	return r.prepareBounds(&search.SearchBounds)
}

func (r *repository) list(ctx context.Context, q *summaryQuery, cutoff time.Time) (*storage.TraceSummaries, error) {
	search, cursor := q.search, q.cursor
	statement, args := r.traceStatement("queries/trace_summaries.sql", search, cutoff, cursor.TimestampNS, cursor.ID, search.PageSize+1)

	var path string
	if q.activity == nil {
		path = "queries/list_traces.sql"
	} else {
		path = "queries/list_traces_with_activity.sql"
		args = append(args, duck.ActivityArguments(q.activity)...)
	}

	summaries := &storage.TraceSummaries{RetentionStart: cutoff}
	if search.IncludeInstanceIDs {
		ids, err := r.statements.InstanceIDs(ctx, r.db, effectiveStart(search, cutoff), search.EndTime, search.Service)
		if err != nil {
			return nil, err
		}
		summaries.InstanceIDs = ids
	}
	rows, err := r.db.QueryContext(ctx, statement+r.statements.MustLookup(path), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	if err := q.readSummaries(rows, summaries); err != nil {
		return nil, err
	}
	return summaries, nil
}

func (r *repository) traceStatement(path string, search storage.Search, cutoff time.Time, extra ...any) (string, []any) {
	matches := r.statements.MustLookup("queries/trace_matches.sql")
	statement := r.statements.MustLookup(path)
	start := effectiveStart(search, cutoff)
	filters := []any{
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(search.EndTime.Add(-time.Nanosecond.Duration())).String(),
		search.Service, search.Operation, strconv.FormatUint(search.MinDurationNS, 10), search.Status, string(search.SpanSelection),
		search.Instance, search.Protocol,
	}
	return strings.Concat(matches, statement), slices.Concat(filters, extra)
}

func (r *repository) prepareBounds(bounds *storage.SearchBounds) error {
	bounds.StartTime, bounds.EndTime = bounds.StartTime.UTC(), bounds.EndTime.UTC()
	if err := r.config.ValidateRange(bounds.StartTime, bounds.EndTime); err != nil {
		return err
	}

	var err error
	bounds.PageSize, err = r.pageSize(bounds.PageSize)
	return err
}

func (r *repository) pageSize(size int) (int, error) {
	if size == 0 {
		return r.config.MaxResults, nil
	}
	if size < 1 || size > r.config.MaxResults {
		return 0, query.ErrInvalidQuery
	}
	return size, nil
}

func effectiveStart(s storage.Search, cutoff time.Time) time.Time {
	if cutoff.After(s.StartTime) {
		return cutoff
	}
	return s.StartTime
}

func (q *summaryQuery) readSummaries(rows *sql.Rows, summaries *storage.TraceSummaries) error {
	var lastID int64
	for rows.Next() {
		var (
			row       storage.Summary
			id, count int64
			timestamp uint64
			status    string
			bucket    sql.Null[int]
		)

		if err := rows.Scan(
			&id, &row.TraceID, &row.Service, &row.Operation, &row.Scope, &status,
			&timestamp, &row.DurationNS, &bucket, &count,
		); err != nil {
			return err
		}

		if bucket.Valid {
			q.activity.Buckets[bucket.V].Count = count
			continue
		}
		if len(summaries.Rows) == q.search.PageSize {
			last := summaries.Rows[len(summaries.Rows)-1]
			token, err := q.cursor.Token(last.StartTime, lastID)
			summaries.NextPageToken = token
			return err
		}

		lastID = id
		row.StartTime = query.Timestamp(timestamp)
		code, known := trace.Status_StatusCode_value[status]
		if !known {
			// Protobuf JSON represents an unrecognized enum value by its number.
			value, err := strconv.ParseInt(status, 10, 32)
			if err != nil {
				return err
			}

			code = int32(value)
		}
		row.Status = trace.Status_StatusCode(code)
		summaries.Rows = append(summaries.Rows, row)
	}
	return rows.Err()
}
