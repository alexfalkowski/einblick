package storage

import (
	"embed"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage/internal/ingest"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

//go:embed queries
var queries embed.FS

// NewRepository loads the metric SQL and composes diagnostics. Start and
// migrate db before using the repository.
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
	// config supplies the shared bounds and page size limits for telemetry reads.
	config *query.Config

	// admission shares query concurrency and deadlines with logs and traces.
	admission *query.Admission

	// db is the live DuckDB volume shared by telemetry signals.
	db *duck.DB

	// statements holds the embedded SQL for metric persistence and reads.
	statements query.Set

	// writer commits OTLP exports against the live database.
	writer *ingest.Writer
}

func (r *repository) Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (PointCounts, error) {
	counts, err := r.writer.Add(ctx, req)
	return PointCounts(counts), err
}
