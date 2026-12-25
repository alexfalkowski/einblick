package search

import (
	"strconv"

	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/slices"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// List reads one summary per matching trace.
func (r *Reader) List(ctx context.Context, search storage.Search) (*storage.TraceSummaries, error) {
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

func (r *Reader) summaryQuery(search storage.Search) (*summaryQuery, error) {
	if err := search.Prepare(r.config); err != nil {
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

func (r *Reader) list(ctx context.Context, q *summaryQuery, cutoff time.Time) (*storage.TraceSummaries, error) {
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
	if search.SpanSelection == storage.RootSpans {
		ids, err := r.statements.InstanceIDs(ctx, r.db, effectiveStart(search, cutoff), search.EndTime, search.Service)
		if err != nil {
			return nil, err
		}
		summaries.InstanceIDs = ids

		operations, err := r.operations(ctx, search, cutoff)
		if err != nil {
			return nil, err
		}
		summaries.Operations = operations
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

func (r *Reader) operations(ctx context.Context, search storage.Search, cutoff time.Time) ([]string, error) {
	bounds := storage.SearchBounds{StartTime: search.StartTime, EndTime: search.EndTime}
	scope := storage.Search{
		SearchBounds:  bounds,
		Service:       search.Service,
		Instance:      search.Instance,
		Protocol:      search.Protocol,
		SpanSelection: storage.RootSpans,
	}
	statement, args := r.traceStatement("queries/trace_operations.sql", scope, cutoff)
	return duck.QueryStrings(ctx, r.db, statement, args...)
}

func (r *Reader) traceStatement(path string, search storage.Search, cutoff time.Time, extra ...any) (string, []any) {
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
