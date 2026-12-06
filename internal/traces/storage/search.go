package storage

import (
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// SearchBounds sets the time range, result limit and continuation for a trace search.
type SearchBounds struct {
	// StartTime is inclusive and selects spans by start time.
	StartTime time.Time
	// EndTime is exclusive and selects spans by start time.
	EndTime time.Time
	// PageToken continues the operation with the same filters and time scope.
	PageToken string
	// PageSize uses the configured maximum when zero.
	PageSize int
}

// SpanSelection identifies which spans can match a trace search.
type SpanSelection string

// AllSpans includes root and child spans.
const AllSpans SpanSelection = strings.Empty

// RootSpans includes spans without a parent ID.
const RootSpans SpanSelection = "root"

// Search selects one summary per trace with a span matching all filters.
type Search struct {
	// Service exactly matches service.name when supplied.
	Service string
	// Instance exactly matches service.instance.id when supplied.
	Instance string `json:"instance,omitempty"`
	// Protocol selects spans from the HTTP or gRPC instrumentation scope.
	Protocol string `json:"protocol,omitempty"`
	// Operation exactly matches the span name when supplied.
	Operation string
	// Status is the canonical OTLP status name, or empty to match every status.
	Status string
	// SpanSelection limits which spans can match. It defaults to AllSpans.
	SpanSelection SpanSelection `json:"span_selection,omitempty"`
	// SearchBounds defines the time scope and pagination.
	SearchBounds
	// MinDurationNS selects spans lasting at least this many nanoseconds.
	MinDurationNS uint64
	// IncludeInstanceIDs requests the service-wide reporting IDs for the selected interval.
	IncludeInstanceIDs bool `json:"-"`
}

// Summary describes the latest matching span of one trace.
type Summary struct {
	// StartTime is the matching span's exact start.
	StartTime time.Time
	// TraceID identifies the distributed trace in hexadecimal.
	TraceID string
	// Service is the matching span's service.name.
	Service string
	// Operation is the matching span's name.
	Operation string
	// Scope is the matching span's instrumentation scope name.
	Scope string
	// DurationNS is the matching span's exact duration in nanoseconds.
	DurationNS uint64
	// Status is the matching span's OTLP status code.
	Status trace.Status_StatusCode
}

// TraceSummaries contains the latest matching span from each selected trace.
type TraceSummaries struct {
	// InstanceIDs lists the requested reporting IDs, most recent first.
	InstanceIDs []string
	// RetentionStart is the inclusive retention cutoff used for this search.
	RetentionStart time.Time
	// NextPageToken continues this query; empty means no further rows.
	NextPageToken string
	// Rows contains the matching results in their query order.
	Rows []Summary
}

func (r *repository) List(ctx context.Context, search Search) (*TraceSummaries, error) {
	cursor, err := r.searchCursor(&search)
	if err != nil {
		return nil, err
	}

	var summaries *TraceSummaries
	err = r.admission.Run(ctx, search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		summaries, err = r.list(ctx, search, cursor, cutoff, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return summaries, nil
}

func (r *repository) searchCursor(search *Search) (*query.Cursor, error) {
	if err := r.prepareSearch(search); err != nil {
		return nil, err
	}

	token := search.PageToken
	search.PageToken = strings.Empty
	return query.NewCursor(*search, token, search.EndTime)
}

func (r *repository) prepareSearch(search *Search) error {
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

func (s Search) effectiveStart(cutoff time.Time) time.Time {
	if cutoff.After(s.StartTime) {
		return cutoff
	}
	return s.StartTime
}

func (r *repository) list(
	ctx context.Context, search Search, cursor *query.Cursor, cutoff time.Time, dst *query.Activity,
) (*TraceSummaries, error) {
	statement, args := r.traceStatement("queries/trace_summaries.sql", search, cutoff, cursor.TimestampNS, cursor.ID, search.PageSize+1)

	var path string
	if dst == nil {
		path = "queries/list_traces.sql"
	} else {
		path = "queries/list_traces_with_activity.sql"
		args = append(args, dst.Arguments()...)
	}

	summaries := &TraceSummaries{RetentionStart: cutoff}
	if search.IncludeInstanceIDs {
		ids, err := r.statements.InstanceIDs(ctx, r.db, search.effectiveStart(cutoff), search.EndTime, search.Service)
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

	if err := summaries.read(rows, search.PageSize, cursor, dst); err != nil {
		return nil, err
	}
	return summaries, nil
}

func (summaries *TraceSummaries) read(rows *sql.Rows, size int, cursor *query.Cursor, dst *query.Activity) error {
	var lastID int64
	for rows.Next() {
		var row Summary
		var id, count int64
		var timestamp uint64
		var status string
		var bucket sql.Null[int]
		if err := rows.Scan(
			&id, &row.TraceID, &row.Service, &row.Operation, &row.Scope, &status,
			&timestamp, &row.DurationNS, &bucket, &count,
		); err != nil {
			return err
		}
		if bucket.Valid {
			dst.Buckets[bucket.V].Count = count
			continue
		}
		if len(summaries.Rows) == size {
			last := summaries.Rows[len(summaries.Rows)-1]
			token, err := cursor.Token(last.StartTime, lastID)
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

func (r *repository) traceStatement(path string, search Search, cutoff time.Time, extra ...any) (string, []any) {
	matches := r.statements.MustLookup("queries/trace_matches.sql")
	statement := r.statements.MustLookup(path)
	start := search.effectiveStart(cutoff)
	filters := []any{
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(search.EndTime.Add(-time.Nanosecond.Duration())).String(),
		search.Service, search.Operation, strconv.FormatUint(search.MinDurationNS, 10), search.Status, string(search.SpanSelection),
		search.Instance, search.Protocol,
	}
	return strings.Concat(matches, statement), slices.Concat(filters, extra)
}

func (r *repository) prepareBounds(bounds *SearchBounds) error {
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
