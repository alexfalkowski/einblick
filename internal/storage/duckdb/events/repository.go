package events

import (
	"embed"
	"reflect"

	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	duck "github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/einblick/v3/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/stream/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
)

//go:embed queries
var queries embed.FS

// Repository stores, lists and expires events.
type Repository interface {
	// Repository serves the event receiver and browser queries.
	storage.Repository
	// Expire limits deletion to covered rows when a verified snapshot path is supplied.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}

// RepositoryParams supplies the database and diagnostics for event storage.
type RepositoryParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Config defines the result limit, time bounds and retention for event queries.
	Config *query.Config
	// Admission shares the query budget across callers.
	Admission *query.Admission
	// DB is the live DuckDB handle. Migrate it before using the repository.
	DB *duck.DB
	// Logger records repository diagnostics. A nil logger disables diagnostics.
	Logger *logger.Logger
}

// NewRepository prepares a DuckDB event repository with diagnostics.
func NewRepository(params RepositoryParams) (Repository, error) {
	statements, err := duck.LoadStatements(queries, "queries")
	if err != nil {
		return nil, err
	}

	repo := &repository{db: params.DB, config: params.Config, admission: params.Admission, statements: statements}
	return &loggingRepository{Repository: repo, logger: params.Logger}, nil
}

type repository struct {
	db         *duck.DB
	config     *query.Config
	admission  *query.Admission
	statements duck.Statements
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
		metadata.Subject, metadata.SpecVersion, metadata.DataSchema, metadata.DataContentType, metadata.UsesReceivedTime,
		query.UnixNanoseconds(metadata.EventTime).String(), query.UnixNanoseconds(metadata.ReceivedTime).String(),
		metadata.CDVersion, metadata.ServiceName, metadata.EnvironmentID, metadata.EnvironmentSource, metadata.ArtifactID,
		event.Extensions, event.Content)
	if err != nil {
		return err
	}

	count, err := inserted.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		lookup := r.statements.MustLookup("queries/event_content.sql")
		row := tx.QueryRowContext(ctx, lookup, metadata.Source, metadata.ID)
		if err := compareEvent(row, event); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// The first receipt determines retention when the producer omitted time.
// A later retry must compare only the supplied context and JSON values.
func compareEvent(row *sql.Row, event storage.Event) error {
	var stored storage.Metadata
	var content, extensions string
	var timestamp uint64
	if err := row.Scan(&content, &extensions, &stored.Type, &stored.Subject, &stored.SpecVersion, &stored.DataSchema,
		&stored.DataContentType, &stored.UsesReceivedTime, &timestamp); err != nil {
		return err
	}
	m := event.Metadata
	if !sameContext(stored, m) || (!m.UsesReceivedTime && !query.Timestamp(timestamp).Equal(m.EventTime)) ||
		!sameContent(extensions, event.Extensions) || !sameContent(content, event.Content) {
		return storage.ErrIdentityConflict
	}
	return nil
}

func sameContext(stored, incoming storage.Metadata) bool {
	return stored.Type == incoming.Type && stored.Subject == incoming.Subject && stored.SpecVersion == incoming.SpecVersion &&
		stored.DataSchema == incoming.DataSchema && stored.DataContentType == incoming.DataContentType &&
		stored.UsesReceivedTime == incoming.UsesReceivedTime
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
