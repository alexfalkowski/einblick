package logs

import (
	"embed"

	"github.com/alexfalkowski/einblick/v3/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/logs/internal/search"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/einblick/v3/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

//go:embed queries
var queries embed.FS

// Repository persists, queries and expires log records in DuckDB.
type Repository interface {
	// Repository serves ingestion and query callers.
	storage.Repository
	// Expire deletes old live records. A nonempty path limits deletion to records covered by the verified snapshot.
	Expire(ctx context.Context, path string) (int64, error)
}

// RepositoryParams supplies the database and shared dependencies for log storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config defines the local query bounds and retention.
	Config *query.Config
	// Admission shares the query budget across callers.
	Admission *query.Admission
	// DB is the live DuckDB handle. Migrate it before using the repository.
	DB *sql.DB
	// Pool provides buffers for encoding OTLP records and metadata.
	Pool *sync.BufferPool
	// Logger records repository diagnostics. A nil logger disables diagnostics.
	Logger *logger.Logger
}

// NewRepository loads the embedded SQL and adds diagnostics for writes,
// record queries, and expiration.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := sql.LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{
		config:     params.Config,
		db:         params.DB,
		pool:       params.Pool,
		statements: statements,
		reader:     search.NewReader(params.DB, statements, params.Config, params.Admission),
	}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	config     *query.Config
	db         *sql.DB
	pool       *sync.BufferPool
	statements sql.Statements
	reader     *search.Reader

	// Prevent expiration from deleting headers being reused by an export.
	headers sync.RWMutex
}

func (r *repository) List(ctx context.Context, filters storage.Query) (*storage.LogRecords, error) {
	return r.reader.List(ctx, filters)
}

func (r *repository) ListWithActivity(ctx context.Context, filters storage.Query) (*storage.LogRecords, *query.Activity, error) {
	return r.reader.ListWithActivity(ctx, filters)
}

func (r *repository) Activity(ctx context.Context, filters storage.Query) (*query.Activity, error) {
	return r.reader.Activity(ctx, filters)
}
