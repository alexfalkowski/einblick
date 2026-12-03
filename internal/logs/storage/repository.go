package storage

import (
	"embed"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
	"github.com/alexfalkowski/go-sync"
	collector "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	logs "go.opentelemetry.io/proto/otlp/logs/v1"
)

//go:embed queries
var queries embed.FS

// RepositoryParams supplies the database and shared dependencies for log storage.
type RepositoryParams struct {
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
// page queries, and expiration.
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

// Add commits all records and their resource/scope context before returning
// their count. Empty requests are successful no-ops. Encoding and database
// failures return zero and an error; accepted rows are never evicted here.
// Duplicate exports create additional records. The request context bounds SQL
// work, and the shared transport owns admission size/rate/deadline limits.
func (r *repository) Add(ctx context.Context, req *collector.ExportLogsServiceRequest) (int, error) {
	received := time.Now().UnixNano()

	count := 0
	for _, resource := range req.GetResourceLogs() {
		count += recordCount(resource)
	}
	if count == 0 {
		return 0, nil
	}

	insertResource := r.statements.MustLookup("queries/insert_resource.sql")

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	for _, resource := range req.GetResourceLogs() {
		if recordCount(resource) == 0 {
			continue
		}

		header := &logs.ResourceLogs{Resource: resource.GetResource(), SchemaUrl: resource.GetSchemaUrl()}
		resourceID, err := r.insertHeader(ctx, tx, insertResource, header)
		if err != nil {
			return 0, err
		}

		for _, scope := range resource.GetScopeLogs() {
			if err := r.writeScope(ctx, tx, scope, resourceID, received); err != nil {
				return 0, err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, errors.Prefix("logs: commit", err)
	}
	return count, nil
}

func (r *repository) writeScope(ctx context.Context, tx *sql.Tx, scope *logs.ScopeLogs, resourceID, received int64) error {
	records := scope.GetLogRecords()
	if len(records) == 0 {
		return nil
	}

	insertScope := r.statements.MustLookup("queries/insert_scope.sql")

	header := &logs.ScopeLogs{Scope: scope.GetScope(), SchemaUrl: scope.GetSchemaUrl()}
	scopeID, err := r.insertHeader(ctx, tx, insertScope, header, resourceID)
	if err != nil {
		return err
	}

	timestamps := make([]string, len(records))
	observed := make([]string, len(records))
	contents := make([]string, len(records))
	for i, record := range records {
		if err := ctx.Err(); err != nil {
			return err
		}

		// Decimal binding avoids database/sql's signed conversion of uint64
		// through instrumented statements. DuckDB stores exact UBIGINTs.
		timestamps[i] = strconv.FormatUint(record.GetTimeUnixNano(), 10)
		observed[i] = strconv.FormatUint(record.GetObservedTimeUnixNano(), 10)
		content, err := r.encode(record)
		if err != nil {
			return err
		}
		contents[i] = content
	}

	insertLogs := r.statements.MustLookup("queries/insert_logs.sql")
	_, err = tx.ExecContext(ctx, insertLogs, timestamps, observed, contents, scopeID, received)
	return err
}

func (r *repository) insertHeader(ctx context.Context, tx *sql.Tx, query string, header proto.Message, args ...any) (int64, error) {
	content, err := r.encode(header)
	if err != nil {
		return 0, err
	}

	args = append(args, content)

	var id int64
	err = tx.QueryRowContext(ctx, query, args...).Scan(&id)
	return id, err
}

func (r *repository) encode(message proto.Message) (string, error) {
	content := r.pool.Get()
	defer r.pool.Put(content)

	if err := proto.NewJSON().Encode(content, message); err != nil {
		return strings.Empty, errors.Join(ErrInvalidLog, err)
	}
	return content.String(), nil
}

func recordCount(resource *logs.ResourceLogs) int {
	count := 0
	for _, scope := range resource.GetScopeLogs() {
		count += len(scope.GetLogRecords())
	}
	return count
}
