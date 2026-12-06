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
// waits and SQL execution. An error discards partial records.
func (r *repository) List(ctx context.Context, filters Query) (*LogRecords, error) {
	var records *LogRecords
	err := r.search(ctx, filters, func(ctx context.Context, filters Query, retentionStart time.Time) error {
		var err error
		records, err = r.readRecords(ctx, r.db, filters, retentionStart)
		return err
	})
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *repository) readRecords(ctx context.Context, db query.Reader, filters Query, retentionStart time.Time) (*LogRecords, error) {
	position, err := queryCursor(filters)
	if err != nil {
		return nil, err
	}

	if filters.StartTime.Before(retentionStart) {
		filters.StartTime = retentionStart
	}

	var ids []string
	if filters.IncludeInstanceIDs {
		ids, err = r.statements.InstanceIDs(ctx, db, filters.StartTime, filters.EndTime, filters.Service)
		if err != nil {
			return nil, err
		}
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

	records, err := scanRecords(ctx, rows, filters.PageSize, position)
	if err != nil {
		return nil, err
	}

	records.RetentionStart = retentionStart
	records.InstanceIDs = ids
	return records, nil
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

func (r *repository) logStatement(path string, filters Query, args ...any) (string, []any) {
	statement := r.statements.MustLookup(path)
	filter := r.statements.MustLookup("queries/filter_logs.sql")
	filterValues := filterArgs(filters)
	if !strings.IsEmpty(filters.Service) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_service.sql"))
		filterValues = append(filterValues, filters.Service)
	}
	if !strings.IsEmpty(filters.Instance) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_instance.sql"))
		filterValues = append(filterValues, filters.Instance)
	}
	if !strings.IsEmpty(filters.Protocol) {
		filter = strings.Concat(filter, r.statements.MustLookup("queries/filter_protocol.sql"))
		filterValues = append(filterValues, filters.Protocol)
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

func scanRecords(ctx context.Context, rows *sql.Rows, size int, position *query.Cursor) (*LogRecords, error) {
	records := &LogRecords{Logs: make([]*Log, 0, size)}
	for rows.Next() {
		var log Log
		var event, received uint64
		var resource, scope, record string
		if err := rows.Scan(&log.ID, &event, &received, &resource, &scope, &record); err != nil {
			return nil, err
		}

		log.EventTime, log.ReceiveTime = query.Timestamp(event), query.Timestamp(received)
		log.Resource, log.Scope, log.Record = json.RawMessage(resource), json.RawMessage(scope), json.RawMessage(record)

		records.Logs = append(records.Logs, &log)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(records.Logs) <= size {
		return records, nil
	}

	records.Logs = records.Logs[:size]
	last := records.Logs[len(records.Logs)-1]

	token, err := position.Token(last.EventTime, last.ID)
	if err != nil {
		return nil, err
	}

	records.NextPageToken = token
	return records, nil
}

func (r *repository) validateQuery(filters Query) error {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return err
	}

	if filters.PageSize < 1 || filters.PageSize > r.config.MaxResults {
		return query.ErrInvalidQuery
	}
	if !query.IsProtocolValid(filters.Protocol) {
		return query.ErrInvalidQuery
	}

	if !strings.IsEmpty(filters.Severity) {
		if _, ok := logs.SeverityNumber_value[strings.Concat("SEVERITY_NUMBER_", filters.Severity)]; !ok {
			return query.ErrInvalidQuery
		}
	}

	if !strings.IsEmpty(filters.TraceID) && !IsTraceIDValid(filters.TraceID) {
		return query.ErrInvalidQuery
	}

	return nil
}

func queryCursor(filters Query) (*query.Cursor, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty
	return query.NewCursor(filters, token, filters.EndTime)
}
