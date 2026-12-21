package search

import (
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/traces/internal/record"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/einblick/v3/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/duckdb/duckdb-go/v2"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// Get reads all retained spans for the trace ID from one snapshot.
func (r *Reader) Get(ctx context.Context, traceID string) (*storage.Trace, error) {
	id, err := hex.DecodeString(traceID)
	if err != nil || len(id) != len(tracer.TraceID{}) || !tracer.TraceID(id).IsValid() {
		return nil, query.ErrInvalidQuery
	}

	var result *storage.Trace
	err = r.admission.RunRetained(ctx, func(ctx context.Context, cutoff time.Time) error {
		result, err = r.get(ctx, id, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *Reader) get(ctx context.Context, id []byte, cutoff time.Time) (*storage.Trace, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	args := []any{id, query.UnixNanoseconds(cutoff).String()}
	retained := r.statements.MustLookup("queries/retained_trace_scopes.sql")
	resourceQuery := retained + r.statements.MustLookup("queries/get_trace_resources.sql")
	resources, err := readTraceHeaders[trace.ResourceSpans](tx.QueryContext(ctx, resourceQuery, args...))
	if err != nil {
		return nil, err
	}
	scopeQuery := retained + r.statements.MustLookup("queries/get_trace_scopes.sql")
	scopes, err := readTraceHeaders[trace.ScopeSpans](tx.QueryContext(ctx, scopeQuery, args...))
	if err != nil {
		return nil, err
	}

	result := &storage.Trace{RetentionStart: cutoff}
	rows, err := tx.QueryContext(ctx, r.statements.MustLookup("queries/get_trace.sql"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			resourceID, scopeID int64
			stored              record.Span
			span                storage.Span
		)
		if err := rows.Scan(append(stored.Columns(), &resourceID, &scopeID, &span.ParentState)...); err != nil {
			return nil, err
		}
		span.Record, err = stored.Decode()
		if err != nil {
			return nil, err
		}
		span.Resource, span.Scope = resources[resourceID], scopes[scopeID]
		result.Spans = append(result.Spans, span)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

type traceHeader interface {
	trace.ResourceSpans | trace.ScopeSpans
}

type traceHeaderMessage[T traceHeader] interface {
	*T
	proto.Message
}

// readTraceHeaders shares a stored header across equivalent resource or scope IDs.
func readTraceHeaders[T traceHeader, M traceHeaderMessage[T]](rows *sql.Rows, err error) (map[int64]M, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	headers := make(map[int64]M)
	identities := make(map[string]M)
	for rows.Next() {
		var (
			ids     duckdb.Composite[[]int64]
			content []byte
		)
		if err := rows.Scan(&ids, &content); err != nil {
			return nil, err
		}
		header := M(new(T))
		if err := proto.NewJSON().Decode(bytes.NewReader(content), header); err != nil {
			return nil, err
		}
		identity, err := traceHeaderIdentity(header)
		if err != nil {
			return nil, err
		}
		if existing, ok := identities[identity]; ok {
			header = existing
		} else {
			identities[identity] = header
		}
		for _, id := range ids.Get() {
			headers[id] = header
		}
	}
	return headers, rows.Err()
}
