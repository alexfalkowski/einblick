package search

import (
	"strconv"

	"github.com/alexfalkowski/einblick/v3/internal/logs/storage"
	duck "github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

// List executes a fixed, bounded query. It propagates cancellation through queue
// waits and SQL execution. An error discards partial records.
func (r *Reader) List(ctx context.Context, filters storage.Query) (*storage.LogRecords, error) {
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

func (r *Reader) records(ctx context.Context, db duck.Reader, filters storage.Query, cutoff time.Time) (*storage.LogRecords, error) {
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

func scanRecords(rows *sql.Rows, size int, position *query.Cursor) (*storage.LogRecords, error) {
	records := &storage.LogRecords{Logs: make([]*storage.Log, 0, size)}
	for rows.Next() {
		log, err := scanLog(rows)
		if err != nil {
			return nil, err
		}
		records.Logs = append(records.Logs, log)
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

func scanLog(rows *sql.Rows) (*storage.Log, error) {
	var (
		log                                  storage.Log
		event, received, timestamp, observed uint64
		resource, scope                      string
		severity                             logs.SeverityNumber
		traceID, spanID, content             []byte
		message                              *string
	)
	if err := rows.Scan(&log.ID, &event, &received, &resource, &scope, &timestamp, &observed,
		&severity, &traceID, &spanID, &message, &content); err != nil {
		return nil, err
	}

	record := &logs.LogRecord{}
	if err := proto.NewBinary().Decode(bytes.NewReader(content), record); err != nil {
		return nil, err
	}
	record.TimeUnixNano, record.ObservedTimeUnixNano = timestamp, observed
	record.SeverityNumber, record.TraceId, record.SpanId = severity, traceID, spanID
	if message != nil {
		record.Body = &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: *message}}
	}
	log.EventTime, log.ReceiveTime = query.Timestamp(event), query.Timestamp(received)
	log.Resource, log.Scope, log.Record = json.RawMessage(resource), json.RawMessage(scope), record
	return &log, nil
}
