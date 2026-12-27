package events

import (
	"embed"
	"reflect"

	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/encoding/stream/json"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-signal/v2"
)

//go:embed queries
var queries embed.FS

// Repository stores, lists and expires confirmed deployments.
type Repository interface {
	// Repository serves the deployment event receiver and browser queries.
	storage.Repository
	// Expire limits deletion to covered rows when a verified snapshot path is supplied.
	// The count includes committed batches even if a later batch fails.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}

// RepositoryParams supplies the database and diagnostics for deployment storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config defines the result limit, time bounds and retention for deployment queries.
	Config *query.Config
	// Admission shares the query budget across callers.
	Admission *query.Admission
	// DB is the live DuckDB handle. Migrate it before using the repository.
	DB *sql.DB
	// Logger records repository diagnostics. A nil logger disables diagnostics.
	Logger *logger.Logger
}

// NewRepository prepares a DuckDB event repository with diagnostics.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := sql.LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{db: params.DB, config: params.Config, admission: params.Admission, statements: statements}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	db         *sql.DB
	config     *query.Config
	admission  *query.Admission
	statements sql.Statements
}

func (r *repository) Add(ctx context.Context, event storage.Event) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	metadata := event.Metadata
	insert := r.statements.MustLookup("queries/insert_event.sql")
	inserted, err := tx.ExecContext(ctx, insert, metadata.Source, metadata.ID, metadata.Type,
		query.UnixNanoseconds(metadata.EventTime).String(), query.UnixNanoseconds(metadata.ReceivedTime).String(),
		metadata.ServiceName, metadata.EnvironmentID, metadata.EnvironmentSource, metadata.ArtifactID, event.Content)
	if err != nil {
		return err
	}

	count, err := inserted.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		var content string
		lookup := r.statements.MustLookup("queries/event_content.sql")
		if err := tx.QueryRowContext(ctx, lookup, metadata.Source, metadata.ID).Scan(&content); err != nil {
			return err
		}
		if !sameContent(content, event.Content) {
			return storage.ErrIdentityConflict
		}
	}
	return tx.Commit()
}

func sameContent(stored, incoming string) bool {
	if stored == incoming {
		return true
	}

	// Compare JSON values without losing precision in arbitrary custom data.
	a, b := json.NewDecoder(strings.NewReader(stored)), json.NewDecoder(strings.NewReader(incoming))
	a.UseNumber()
	b.UseNumber()
	var first, second any
	return a.Decode(&first) == nil && b.Decode(&second) == nil && reflect.DeepEqual(first, second)
}
