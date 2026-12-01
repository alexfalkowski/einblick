package storage

import (
	"encoding/base64"
	"encoding/hex"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

// logSearch runs a validated query while the local query slot is held.
type logSearch func(ctx context.Context, query Query, retentionStart time.Time) error

// List executes a fixed, bounded query. It propagates cancellation through queue
// waits and SQL execution. No partial page is returned.
func (r *repository) List(ctx context.Context, filters Query) (*Page, error) {
	var page *Page
	err := r.search(ctx, filters, func(ctx context.Context, filters Query, retentionStart time.Time) error {
		var err error
		page, err = r.readPage(ctx, r.db, filters, retentionStart)
		return err
	})
	if err != nil {
		return nil, err
	}

	return page, nil
}

func (r *repository) readPage(ctx context.Context, db logQueryer, filters Query, retentionStart time.Time) (*Page, error) {
	position, err := queryCursor(filters)
	if err != nil {
		return nil, err
	}

	if filters.StartTime.Before(retentionStart) {
		filters.StartTime = retentionStart
	}

	// Give DuckDB an explicit time bound before the composite cursor filter.
	if position.ID > 0 {
		beforeNS, _ := strconv.ParseUint(position.TimestampNS, 10, 64)
		end := query.Timestamp(beforeNS).Add(time.Nanosecond.Duration())
		if end.Before(filters.EndTime) {
			filters.EndTime = end
		}
	}

	cursorArgs := []any{position.TimestampNS, position.TimestampNS, position.ID, filters.PageSize + 1}
	statement, args := r.logStatement("queries/list_logs.sql", filters, cursorArgs...)

	rows, err := db.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	page, err := scanPage(ctx, rows, filters.PageSize, position)
	if err != nil {
		return nil, err
	}

	page.RetentionStart = retentionStart
	return page, nil
}

func (r *repository) search(ctx context.Context, filters Query, run logSearch) error {
	filters.StartTime, filters.EndTime = filters.StartTime.UTC(), filters.EndTime.UTC()
	if filters.PageSize == 0 {
		filters.PageSize = r.config.MaxResults
	}

	if err := r.validateQuery(filters); err != nil {
		return err
	}

	return r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, retentionStart time.Time) error {
		return run(ctx, filters, retentionStart)
	})
}

type logQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func (r *repository) logStatement(path string, filters Query, args ...any) (string, []any) {
	statement := r.statements.MustLookup(path)
	filter := r.statements.MustLookup("queries/filter_logs.sql")
	filterValues := filterArgs(filters)
	if !strings.IsEmpty(filters.Service) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_service.sql"))
		filterValues = append(filterValues, filters.Service)
	}

	querySQL := strings.Concat("WITH filtered_logs AS (", filter, ") ", statement)
	return querySQL, append(filterValues, args...)
}

func filterArgs(filters Query) []any {
	trace, _ := hex.DecodeString(filters.TraceID)

	var severity string
	if !strings.IsEmpty(filters.Severity) {
		severity = strings.Concat("SEVERITY_NUMBER_", filters.Severity)
	} else {
		severity = strings.Empty
	}

	return []any{
		query.UnixNanoseconds(filters.StartTime).String(), query.UnixNanoseconds(filters.EndTime.Add(-time.Nanosecond.Duration())).String(),
		severity, severity, filters.Text, filters.Text,
		filters.TraceID, base64.StdEncoding.EncodeToString(trace),
	}
}

func scanPage(ctx context.Context, rows *sql.Rows, size int, position *query.Cursor) (*Page, error) {
	page := &Page{Logs: make([]*Log, 0, size)}
	for rows.Next() {
		var log Log
		var event, received uint64
		var resource, scope, record string
		if err := rows.Scan(&log.ID, &event, &received, &resource, &scope, &record); err != nil {
			return nil, err
		}

		log.EventTime, log.ReceiveTime = query.Timestamp(event), query.Timestamp(received)
		log.Resource, log.Scope, log.Record = json.RawMessage(resource), json.RawMessage(scope), json.RawMessage(record)

		page.Logs = append(page.Logs, &log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(page.Logs) <= size {
		return page, nil
	}

	page.Logs = page.Logs[:size]
	last := page.Logs[len(page.Logs)-1]

	token, err := position.Token(last.EventTime, last.ID)
	if err != nil {
		return nil, err
	}

	page.NextPageToken = token
	return page, nil
}

func (r *repository) validateQuery(filters Query) error {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return err
	}

	if filters.PageSize < 1 || filters.PageSize > r.config.MaxResults {
		return query.ErrInvalidQuery
	}

	if !strings.IsEmpty(filters.Severity) {
		if _, ok := logs.SeverityNumber_value[strings.Concat("SEVERITY_NUMBER_", filters.Severity)]; !ok {
			return query.ErrInvalidQuery
		}
	}

	if !strings.IsEmpty(filters.TraceID) && !ValidTraceID(filters.TraceID) {
		return query.ErrInvalidQuery
	}

	return nil
}

func queryCursor(filters Query) (*query.Cursor, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty
	return query.NewCursor(filters, token, filters.EndTime)
}
