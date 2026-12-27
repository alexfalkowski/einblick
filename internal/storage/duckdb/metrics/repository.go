package metrics

import (
	"embed"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/ingest"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/service"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-signal/v2"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

//go:embed queries
var queries embed.FS

// Repository persists, queries and expires metric points in DuckDB.
type Repository interface {
	// Repository serves ingestion and query callers.
	storage.Repository
	// Expire deletes old live points. A nonempty path limits deletion to points covered by the verified snapshot.
	// The count includes committed batches even if a later batch fails.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}

// RepositoryParams supplies the database and shared dependencies for metric storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config defines the local query bounds and retention.
	Config *query.Config
	// Admission shares the query budget across callers.
	Admission *query.Admission
	// DB is the live DuckDB handle. Migrate it before using the repository.
	DB *sql.DB
	// Logger records repository diagnostics. A nil logger disables diagnostics.
	Logger *logger.Logger
}

// NewRepository loads the SQL used for metric storage. Start and
// migrate db before using the repository.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := sql.LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}
	repo := &repository{
		config:     params.Config,
		admission:  params.Admission,
		db:         params.DB,
		statements: statements,
		writer:     ingest.NewWriter(params.DB, statements),
		service:    service.NewReader(params.DB, statements, params.Config, params.Admission),
	}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	config *query.Config

	// admission shares query concurrency and deadlines with logs and traces.
	admission *query.Admission

	db         *sql.DB
	statements sql.Statements
	writer     *ingest.Writer
	service    *service.Reader
}

func (r *repository) Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (storage.PointCounts, error) {
	return r.writer.Add(ctx, req)
}

func (r *repository) ServiceMetrics(ctx context.Context, filters storage.ServiceQuery) (*storage.ServiceMetrics, error) {
	return r.service.Query(ctx, filters)
}
