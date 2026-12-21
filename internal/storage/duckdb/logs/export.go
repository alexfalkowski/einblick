package logs

import (
	"encoding/base64"
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v3/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/internal/protojson"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	collector "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

// Add commits all records and their resource/scope context before returning
// their count. Empty requests are successful no-ops. Encoding and database
// failures return zero and an error; accepted rows are never evicted here.
// Duplicate exports create additional records. The request context bounds SQL
// work, and the shared transport owns admission size/rate/deadline limits.
func (r *repository) Add(ctx context.Context, req *collector.ExportLogsServiceRequest) (int, error) {
	received := time.Now().UnixNano()

	count := 0
	for _, resource := range req.GetResourceLogs() {
		count += recordCount(resource)
	}
	if count > 0 {
		if err := r.writeExport(ctx, req, received); err != nil {
			return 0, err
		}
	}

	return count, nil
}

func (r *repository) writeExport(ctx context.Context, req *collector.ExportLogsServiceRequest, received int64) error {
	r.headers.RLock()
	defer r.headers.RUnlock()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, resource := range req.GetResourceLogs() {
		if recordCount(resource) == 0 {
			continue
		}

		header := &logs.ResourceLogs{Resource: resource.GetResource(), SchemaUrl: resource.GetSchemaUrl()}
		content, err := protojson.Header(header)
		if err != nil {
			return errors.Join(storage.ErrInvalidLog, err)
		}
		resourceID, err := r.statements.ResourceID(ctx, tx, content)
		if err != nil {
			return err
		}

		for _, scope := range resource.GetScopeLogs() {
			if err := r.writeScope(ctx, tx, scope, resourceID, received); err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return errors.Prefix("logs: commit", err)
	}
	return nil
}

func (r *repository) writeScope(ctx context.Context, tx *sql.Tx, scope *logs.ScopeLogs, resourceID, received int64) error {
	records := scope.GetLogRecords()
	if len(records) == 0 {
		return nil
	}

	header := &logs.ScopeLogs{Scope: scope.GetScope(), SchemaUrl: scope.GetSchemaUrl()}
	content, err := protojson.Header(header)
	if err != nil {
		return errors.Join(storage.ErrInvalidLog, err)
	}
	scopeID, err := r.statements.ScopeID(ctx, tx, resourceID, content)
	if err != nil {
		return err
	}

	timestamps := make([]uint64, len(records))
	observed := make([]uint64, len(records))
	severities := make([]int32, len(records))
	traceIDs := make([]string, len(records))
	spanIDs := make([]string, len(records))
	systems := make([][]string, len(records))
	messages := make([]any, len(records))
	contents := make([]string, len(records))
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}
		timestamps[i], observed[i] = record.GetTimeUnixNano(), record.GetObservedTimeUnixNano()
		severities[i] = int32(record.GetSeverityNumber())
		traceIDs[i] = hex.EncodeToString(record.GetTraceId())
		spanIDs[i] = hex.EncodeToString(record.GetSpanId())
		systems[i] = logSystems(record.GetAttributes())
		messages[i], contents[i], err = r.logPayload(record)
		if err != nil {
			return err
		}
	}

	insertLogs := r.statements.MustLookup("queries/insert_logs.sql")
	_, err = tx.ExecContext(ctx, insertLogs, timestamps, observed, severities, traceIDs, spanIDs,
		systems, messages, contents, scopeID, received)
	return err
}

// The driver cannot bind BLOBs inside lists. Only the SQL parameters use
// text encodings for binary data. A nil message leaves the body in Protobuf.
func (r *repository) logPayload(record *logs.LogRecord) (any, string, error) {
	if record == nil {
		return nil, strings.Empty, storage.ErrInvalidLog
	}
	var message any
	rest := proto.CloneOf(record)
	rest.TimeUnixNano, rest.ObservedTimeUnixNano = 0, 0
	rest.SeverityNumber, rest.TraceId, rest.SpanId = 0, nil, nil
	if body, ok := rest.GetBody().GetValue().(*common.AnyValue_StringValue); ok {
		message = body.StringValue
		rest.Body = nil
	}

	content := r.pool.Get()
	defer r.pool.Put(content)
	if err := proto.NewBinary().Encode(content, rest); err != nil {
		return nil, strings.Empty, errors.Join(storage.ErrInvalidLog, err)
	}
	return message, base64.StdEncoding.EncodeToString(content.Bytes()), nil
}

// Preserve the "any matching attribute" rule when a key appears more than once.
func logSystems(attributes []*common.KeyValue) []string {
	systems := []string{}
	for _, attribute := range attributes {
		if attribute.GetKey() == "system" {
			if value, ok := attribute.GetValue().GetValue().(*common.AnyValue_StringValue); ok {
				systems = append(systems, value.StringValue)
			}
		}
	}
	return systems
}

func recordCount(resource *logs.ResourceLogs) int {
	count := 0
	for _, scope := range resource.GetScopeLogs() {
		count += len(scope.GetLogRecords())
	}
	return count
}
