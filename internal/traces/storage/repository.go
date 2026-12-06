package storage

import (
	"embed"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage/internal/ingest"
	"github.com/alexfalkowski/go-service/v3/context"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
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

	repo := &repository{
		config: cfg, admission: admission, db: db, statements: statements,
		writer: ingest.NewWriter(db, statements),
	}
	return &loggingRepository{Repository: repo, logger: log}, nil
}

type repository struct {
	config *query.Config

	// admission shares query concurrency and deadlines across signals.
	admission *query.Admission

	db         *duck.DB
	statements query.Set
	writer     *ingest.Writer
}

func (r *repository) Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error) {
	counts, err := r.writer.Add(ctx, req)
	return SpanCounts(counts), err
}
