package storage

import (
	"encoding/hex"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/duckdb/duckdb-go/v2"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// ParentState describes the parent relationship in the retained trace at lookup time.
type ParentState string

const (
	// ParentRoot identifies a span with no parent ID.
	ParentRoot ParentState = "root"
	// ParentPresent identifies a span whose parent is retained.
	ParentPresent ParentState = "present"
	// ParentMissing identifies a span whose referenced parent is absent.
	ParentMissing ParentState = "missing"
)

// Span holds a retained record and its shared, read-only OTLP headers.
type Span struct {
	// Record is the original span, including its attributes, events and links.
	Record *trace.Span
	// Resource is shared by spans with identical resource metadata and schema URL.
	Resource *trace.ResourceSpans
	// Scope is shared by spans with identical scope metadata and schema URL.
	Scope *trace.ScopeSpans
	// ParentState distinguishes roots, retained parents and missing parents.
	ParentState ParentState
}

// Trace contains the spans retained for a single trace ID at lookup time.
type Trace struct {
	// RetentionStart is the inclusive cutoff used for the lookup.
	RetentionStart time.Time
	// Spans contains all retained spans in ascending start-time order.
	Spans []Span
}

func (r *repository) Get(ctx context.Context, traceID string) (*Trace, error) {
	id, err := hex.DecodeString(traceID)
	if err != nil || len(id) != len(tracer.TraceID{}) || !tracer.TraceID(id).IsValid() {
		return nil, query.ErrInvalidQuery
	}

	var result *Trace
	err = r.admission.RunRetained(ctx, func(ctx context.Context, cutoff time.Time) error {
		result, err = r.get(ctx, id, cutoff)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *repository) get(ctx context.Context, id []byte, cutoff time.Time) (*Trace, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	args := []any{id, query.UnixNanoseconds(cutoff).String()}
	retained := r.statements.MustLookup("queries/retained_trace_scopes.sql")
	resourceQuery := retained + r.statements.MustLookup("queries/get_trace_resources.sql")
	resources, err := readTraceHeaders[trace.ResourceSpans](ctx, tx, resourceQuery, args)
	if err != nil {
		return nil, err
	}
	scopeQuery := retained + r.statements.MustLookup("queries/get_trace_scopes.sql")
	scopes, err := readTraceHeaders[trace.ScopeSpans](ctx, tx, scopeQuery, args)
	if err != nil {
		return nil, err
	}

	result := &Trace{RetentionStart: cutoff}
	rows, err := tx.QueryContext(ctx, r.statements.MustLookup("queries/get_trace.sql"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var resourceID, scopeID int64
		var content []byte
		span := Span{Record: &trace.Span{}}
		if err := rows.Scan(&resourceID, &scopeID, &content, &span.ParentState); err != nil {
			return nil, err
		}
		if err := proto.NewJSON().Decode(bytes.NewReader(content), span.Record); err != nil {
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

// readTraceHeaders decodes each distinct header once, including headers shared across exports.
func readTraceHeaders[T trace.ResourceSpans | trace.ScopeSpans](
	ctx context.Context, tx *sql.Tx, statement string, args []any,
) (map[int64]*T, error) {
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	headers := make(map[int64]*T)
	for rows.Next() {
		var ids duckdb.Composite[[]int64]
		var content []byte
		if err := rows.Scan(&ids, &content); err != nil {
			return nil, err
		}
		header := new(T)
		if err := proto.NewJSON().Decode(bytes.NewReader(content), header); err != nil {
			return nil, err
		}
		for _, id := range ids.Get() {
			headers[id] = header
		}
	}
	return headers, rows.Err()
}
