package ingest

import (
	duck "github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// NewWriter uses the live database and SQL loaded by the trace repository.
func NewWriter(db *duck.DB, statements duck.Statements) *Writer {
	return &Writer{db: db, statements: statements}
}

// Writer validates and persists trace exports.
type Writer struct {
	db         *duck.DB
	statements duck.Statements
}

// Add commits accepted spans atomically before returning their counts.
func (w *Writer) Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (storage.SpanCounts, error) {
	receivedNS := time.Now().UnixNano()
	if emptyExport(req) {
		return storage.SpanCounts{}, nil
	}

	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return storage.SpanCounts{}, err
	}
	defer tx.Rollback()

	batch := exportTx{tx: tx, receivedNS: receivedNS}
	groups, err := collectSpans(ctx, req, &batch.counts)
	if err != nil {
		return storage.SpanCounts{}, err
	}

	if len(groups) > 0 {
		if err := w.findRetained(ctx, tx, groups); err != nil {
			return storage.SpanCounts{}, err
		}

		if err := w.storeSpans(ctx, &batch, groups); err != nil {
			return storage.SpanCounts{}, err
		}
	}

	if err := ctx.Err(); err != nil {
		return storage.SpanCounts{}, err
	}

	if err := tx.Commit(); err != nil {
		return storage.SpanCounts{}, errors.Prefix("traces: commit", err)
	}
	return batch.counts, nil
}

func areSpanIDsValid(span *trace.Span) bool {
	traceID, spanID := span.GetTraceId(), span.GetSpanId()
	if len(traceID) != len(tracer.TraceID{}) || len(spanID) != len(tracer.SpanID{}) {
		return false
	}
	parentSpanID := span.GetParentSpanId()
	if len(parentSpanID) != 0 && len(parentSpanID) != len(tracer.SpanID{}) {
		return false
	}
	return tracer.TraceID(traceID).IsValid() && tracer.SpanID(spanID).IsValid()
}

func areSpanTimestampsValid(span *trace.Span) bool {
	start := span.GetStartTimeUnixNano()
	return start != 0 && span.GetEndTimeUnixNano() >= start
}

func emptyExport(req *v1.ExportTraceServiceRequest) bool {
	for _, resource := range req.GetResourceSpans() {
		for _, scope := range resource.GetScopeSpans() {
			if len(scope.GetSpans()) != 0 {
				return false
			}
		}
	}
	return true
}
