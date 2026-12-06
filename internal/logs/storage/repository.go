package storage

import (
	"embed"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
)

//go:embed queries
var queries embed.FS

// RepositoryParams supplies the database and shared dependencies for log storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config defines the local query bounds and retention.
	Config *query.Config
	// Admission shares the query budget across callers.
	Admission *query.Admission
	// DB is the live DuckDB handle. Migrate it before using the repository.
	DB *duck.DB
	// Pool provides buffers for encoding OTLP records and metadata.
	Pool *sync.BufferPool
	// Logger records repository diagnostics. A nil logger disables diagnostics.
	Logger *logger.Logger
}

// NewRepository loads the embedded SQL and adds diagnostics for writes,
// record queries, and expiration.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := query.Load(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{
		config:     params.Config,
		db:         params.DB,
		pool:       params.Pool,
		admission:  params.Admission,
		statements: statements,
	}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

// repository writes one atomic transaction per nonempty OTLP export. It owns no
// background queue, extra connection pool, retries or independent lifecycle.
type repository struct {
	config     *query.Config
	db         *duck.DB
	pool       *sync.BufferPool
	admission  *query.Admission
	statements query.Set
}
