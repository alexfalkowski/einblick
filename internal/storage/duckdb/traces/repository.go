package traces

import (
	"embed"

	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/traces/internal/ingest"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/traces/internal/search"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/einblick/v3/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v3/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

//go:embed queries
var queries embed.FS

// Repository persists, queries and expires spans in DuckDB.
type Repository interface {
	// Repository serves ingestion and query callers.
	storage.Repository
	// Expire deletes old live records. A nonempty path limits deletion to records covered by the verified snapshot.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}

// RepositoryParams supplies the database and shared dependencies for trace storage.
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

// NewRepository loads the embedded SQL and adds diagnostics for span exports,
// queries and expiration. A nil logger disables diagnostics. Start and migrate db
// before using the repository.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := sql.LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{
		db:         params.DB,
		statements: statements,
		writer:     ingest.NewWriter(params.DB, statements),
		reader:     search.NewReader(params.DB, statements, params.Config, params.Admission),
	}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	db         *sql.DB
	statements sql.Statements
	reader     *search.Reader

	writer *ingest.Writer

	// Prevent expiration from deleting headers being reused by an export.
	headers sync.RWMutex
}

func (r *repository) Add(ctx context.Context, req *collector.ExportTraceServiceRequest) (storage.SpanCounts, error) {
	r.headers.RLock()
	defer r.headers.RUnlock()
	return r.writer.Add(ctx, req)
}

func (r *repository) List(ctx context.Context, filters storage.Search) (*storage.TraceSummaries, error) {
	return r.reader.List(ctx, filters)
}

func (r *repository) ListWithActivity(ctx context.Context, filters storage.Search) (*storage.TraceSummaries, *query.Activity, error) {
	return r.reader.ListWithActivity(ctx, filters)
}

func (r *repository) Activity(ctx context.Context, filters storage.Search) (*query.Activity, error) {
	return r.reader.Activity(ctx, filters)
}

func (r *repository) Get(ctx context.Context, traceID string) (*storage.Trace, error) {
	return r.reader.Get(ctx, traceID)
}
