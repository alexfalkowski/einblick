package events

import (
	"embed"
	"reflect"

	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/stream/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
)

//go:embed queries
var queries embed.FS

// Repository stores confirmed deployments and expires covered rows.
type Repository interface {
	// Repository commits deliveries for the HTTP receiver.
	storage.Repository
	// Expire limits deletion to covered rows when a verified snapshot path is supplied.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}

// RepositoryParams supplies the database and diagnostics for deployment storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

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

	repo := &repository{db: params.DB, statements: statements}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	db         *sql.DB
	statements sql.Statements
}

func (r *repository) Add(ctx context.Context, event storage.Event) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	insert := r.statements.MustLookup("queries/insert_event.sql")
	inserted, err := tx.ExecContext(ctx, insert, event.Source, event.ID, event.Type,
		query.UnixNanoseconds(event.EventTime).String(), query.UnixNanoseconds(event.ReceivedTime).String(),
		event.ServiceName, event.EnvironmentID, event.EnvironmentSource, event.ArtifactID, event.Content)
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
		if err := tx.QueryRowContext(ctx, lookup, event.Source, event.ID).Scan(&content); err != nil {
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
