package storage

import (
	"slices"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// PageQuery defines the time scope and row budget for a trace search.
type PageQuery struct {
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
	// Operation exactly matches the span name when supplied.
	Operation string
	// Status is the canonical OTLP status name, or empty to match every status.
	Status string
	// SpanSelection limits which spans can match. It defaults to AllSpans.
	SpanSelection SpanSelection `json:"span_selection,omitempty"`
	// PageQuery defines the time scope and pagination.
	PageQuery
	// MinDurationNS selects spans lasting at least this many nanoseconds.
	MinDurationNS uint64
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

// Page contains one page of matching trace summaries.
type Page struct {
	// RetentionStart is the inclusive retention cutoff used for this page.
	RetentionStart time.Time
	// NextPageToken continues this query; empty means no further rows.
	NextPageToken string
	// Rows contains the matching results in their query order.
	Rows []Summary
}

func (r *repository) List(ctx context.Context, search Search) (*Page, error) {
	cursor, err := r.searchCursor(&search)
	if err != nil {
		return nil, err
	}

	var page *Page
	err = r.admission.Run(ctx, search.EndTime, func(ctx context.Context, cutoff time.Time) error {
		page, err = r.list(ctx, search, cursor, cutoff, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return page, nil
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
	if !strings.IsEmpty(search.Status) {
		if _, known := trace.Status_StatusCode_value[search.Status]; !known {
			return query.ErrInvalidQuery
		}
	}
	return r.preparePage(&search.PageQuery)
}

func (s Search) effectiveStart(cutoff time.Time) time.Time {
	if cutoff.After(s.StartTime) {
		return cutoff
	}
	return s.StartTime
}

func (r *repository) list(ctx context.Context, search Search, cursor *query.Cursor, cutoff time.Time, dst *query.Activity) (*Page, error) {
	statement, args := r.traceStatement("queries/trace_page.sql", search, cutoff, cursor.TimestampNS, cursor.ID, search.PageSize+1)

	var path string
	if dst == nil {
		path = "queries/list_traces.sql"
	} else {
		path = "queries/list_traces_with_activity.sql"
		args = append(args, dst.Arguments()...)
	}

	statement += r.statements.MustLookup(path)
	rows, err := r.db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page := &Page{RetentionStart: cutoff}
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
			return nil, err
		}
		if bucket.Valid {
			dst.Buckets[bucket.V].Count = count
			continue
		}
		if len(page.Rows) == search.PageSize {
			last := page.Rows[len(page.Rows)-1]
			page.NextPageToken, err = cursor.Token(last.StartTime, lastID)
			break
		}

		lastID = id
		row.StartTime = query.Timestamp(timestamp)
		code, known := trace.Status_StatusCode_value[status]
		if !known {
			// Protobuf JSON represents an unrecognized enum value by its number.
			value, err := strconv.ParseInt(status, 10, 32)
			if err != nil {
				return nil, err
			}

			code = int32(value)
		}
		row.Status = trace.Status_StatusCode(code)
		page.Rows = append(page.Rows, row)
	}
	if err != nil {
		return nil, err
	}
	return page, rows.Err()
}

func (r *repository) traceStatement(path string, search Search, cutoff time.Time, extra ...any) (string, []any) {
	matches := r.statements.MustLookup("queries/trace_matches.sql")
	statement := r.statements.MustLookup(path)
	start := search.effectiveStart(cutoff)
	filters := []any{
		query.UnixNanoseconds(start).String(), query.UnixNanoseconds(search.EndTime.Add(-time.Nanosecond.Duration())).String(),
		search.Service, search.Operation, strconv.FormatUint(search.MinDurationNS, 10), search.Status, string(search.SpanSelection),
	}
	return strings.Concat(matches, statement), slices.Concat(filters, extra)
}

func (r *repository) preparePage(page *PageQuery) error {
	page.StartTime, page.EndTime = page.StartTime.UTC(), page.EndTime.UTC()
	if err := r.config.ValidateRange(page.StartTime, page.EndTime); err != nil {
		return err
	}

	var err error
	page.PageSize, err = r.pageSize(page.PageSize)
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
