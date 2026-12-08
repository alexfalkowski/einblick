package traces

import (
	"embed"

	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/traces/internal/ingest"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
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
		config:     params.Config,
		admission:  params.Admission,
		db:         params.DB,
		statements: statements,
		Writer:     ingest.NewWriter(params.DB, statements),
	}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	config *query.Config

	// admission shares query concurrency and deadlines across signals.
	admission *query.Admission

	db         *sql.DB
	statements sql.Statements

	// Writer commits incoming exports in a single transaction.
	*ingest.Writer
}
