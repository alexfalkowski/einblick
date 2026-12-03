package storage

import (
	"embed"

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
	groups, err := collectSpans(ctx, req, &batch.counts)
	if err != nil {
		return SpanCounts{}, err
	}

	if len(groups) > 0 {
		if err := r.findRetained(ctx, tx, groups); err != nil {
			return SpanCounts{}, err
		}

		if err := r.storeSpans(ctx, &batch, groups); err != nil {
			return SpanCounts{}, err
		}
	}

	if err := ctx.Err(); err != nil {
		return SpanCounts{}, err
	}

	if err := tx.Commit(); err != nil {
		return SpanCounts{}, errors.Prefix("traces: commit", err)
	}
	return batch.counts, nil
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
