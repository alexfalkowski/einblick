package storage

import (
	"embed"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

//go:embed queries
var queries embed.FS

// NewRepository loads the embedded SQL and adds diagnostics for span exports,
// queries and expiration. A nil logger disables diagnostics. Start and migrate db
// before using the repository.
func NewRepository(cfg *query.Config, admission *query.Admission, db *duck.DB, log *logger.Logger) (Repository, error) {
	statements, err := query.Load(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{config: cfg, admission: admission, db: db, statements: statements}
	return &loggingRepository{Repository: repo, logger: log}, nil
}

type repository struct {
	config     *query.Config
	admission  *query.Admission
	db         *duck.DB
	statements query.Set
}

func (r *repository) Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error) {
	receivedNS := time.Now().UnixNano()
	if emptyExport(req) {
		return SpanCounts{}, nil
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return SpanCounts{}, err
	}
	defer tx.Rollback()

	batch := exportTx{tx: tx, receivedNS: receivedNS}
	for _, resource := range req.GetResourceSpans() {
		batch.resource = headerRow{message: &trace.ResourceSpans{Resource: resource.GetResource(), SchemaUrl: resource.GetSchemaUrl()}}
		for _, scope := range resource.GetScopeSpans() {
			if err := r.writeScope(ctx, &batch, scope); err != nil {
				return SpanCounts{}, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return SpanCounts{}, errors.Prefix("traces: commit", err)
	}
	return batch.counts, nil
}

func (r *repository) writeScope(ctx context.Context, batch *exportTx, scope *trace.ScopeSpans) error {
	scopeHeader := headerRow{message: &trace.ScopeSpans{Scope: scope.GetScope(), SchemaUrl: scope.GetSchemaUrl()}}

	for _, span := range scope.GetSpans() {
		if !validSpanIDs(span) {
			batch.counts.InvalidIDs++
			continue
		}
		if !validSpanTimestamps(span) {
			batch.counts.InvalidTimestamps++
			continue
		}

		same, err := r.matchesStoredSpan(ctx, batch, &scopeHeader, span)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if err := r.insertSpan(ctx, batch, &scopeHeader, span); err != nil {
				return err
			}
			batch.counts.Stored++
		case err != nil:
			return err
		case same:
			batch.counts.Replayed++
		default:
			batch.counts.Conflicting++
		}
	}

	return nil
}

func (r *repository) insertSpan(ctx context.Context, batch *exportTx, scope *headerRow, span *trace.Span) error {
	tx := batch.tx
	if batch.resource.rowID == 0 {
		id, err := r.insertHeader(ctx, tx, "queries/insert_resource.sql", batch.resource.message)
		if err != nil {
			return err
		}
		batch.resource.rowID = id
	}
	if scope.rowID == 0 {
		id, err := r.insertHeader(ctx, tx, "queries/insert_scope.sql", scope.message, batch.resource.rowID)
		if err != nil {
			return err
		}
		scope.rowID = id
	}

	content, err := encodeJSON(span)
	if err != nil {
		return err
	}

	// Match the OTLP unsigned range without database/sql's signed uint64 conversion.
	start := strconv.FormatUint(span.GetStartTimeUnixNano(), 10)
	end := strconv.FormatUint(span.GetEndTimeUnixNano(), 10)
	insert := r.statements.MustLookup("queries/insert_span.sql")

	_, err = tx.ExecContext(ctx, insert, span.GetTraceId(), span.GetSpanId(), scope.rowID, start, end, batch.receivedNS, content)
	return err
}

func (r *repository) insertHeader(ctx context.Context, tx *sql.Tx, path string, message proto.Message, args ...any) (int64, error) {
	content, err := encodeJSON(message)
	if err != nil {
		return 0, err
	}

	insert := r.statements.MustLookup(path)
	args = append(args, content)

	var id int64
	err = tx.QueryRowContext(ctx, insert, args...).Scan(&id)
	return id, err
}

func encodeJSON(message proto.Message) (string, error) {
	var content bytes.Buffer
	err := proto.NewJSON().Encode(&content, message)
	return content.String(), err
}

func validSpanIDs(span *trace.Span) bool {
	traceID, spanID := span.GetTraceId(), span.GetSpanId()
	if len(traceID) != len(tracer.TraceID{}) || len(spanID) != len(tracer.SpanID{}) {
		return false
	}
	return tracer.TraceID(traceID).IsValid() && tracer.SpanID(spanID).IsValid()
}

func validSpanTimestamps(span *trace.Span) bool {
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
