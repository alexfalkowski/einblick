package logs

import (
	"encoding/base64"
	"encoding/hex"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// List executes a fixed, bounded query. It propagates cancellation through queue
// waits and SQL execution. An error discards partial records.
func (r *repository) List(ctx context.Context, filters storage.Query) (*storage.LogRecords, error) {
	if err := filters.Prepare(r.config); err != nil {
		return nil, err
	}

	var records *storage.LogRecords
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		var err error
		records, err = r.records(ctx, r.db, filters, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}

	return records, nil
}

func (r *repository) records(ctx context.Context, db duck.Reader, filters storage.Query, cutoff time.Time) (*storage.LogRecords, error) {
	token := filters.PageToken
	filters.PageToken = strings.Empty
	position, err := query.NewCursor(filters, token, filters.EndTime)
	if err != nil {
		return nil, err
	}

	if filters.StartTime.Before(cutoff) {
		filters.StartTime = cutoff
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

	records, err := scanRecords(rows, filters.PageSize, position)
	if err != nil {
		return nil, err
	}

	records.RetentionStart = cutoff
	records.InstanceIDs = ids
	return records, nil
}

func (r *repository) logStatement(path string, filters storage.Query, args ...any) (string, []any) {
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

func filterArgs(filters storage.Query) []any {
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

func scanRecords(rows *sql.Rows, size int, position *query.Cursor) (*storage.LogRecords, error) {
	records := &storage.LogRecords{Logs: make([]*storage.Log, 0, size)}
	for rows.Next() {
		var log storage.Log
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
