package migrate

import (
	"embed"
	"fmt"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	"github.com/pressly/goose/v3/database/dialect"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrator checks snapshot compatibility and applies pending local schema migrations.
// Each migration and its history row commit together. Earlier completed
// migrations survive a later failure.
//
// Callers supply the database for each operation. Restore validates a read-only
// snapshot before the live pool opens for migration.
type Migrator interface {
	// Migrate applies pending migrations during startup. A database newer than
	// the embedded schema fails without rewriting its version. Migrate never downgrades a schema.
	Migrate(ctx context.Context, db *sql.DB) error

	// ValidateSnapshot checks the required schema and migration history in a staged database.
	ValidateSnapshot(ctx context.Context, db *sql.DB) error
}

// NewMigrator loads the embedded migrations and snapshot check. It uses querier
// for Goose's migration history and the supplied tracer to group startup SQL
// operations under one migration span.
func NewMigrator(querier dialect.Querier, tracer Tracer) (Migrator, error) {
	store, err := database.NewStoreFromQuerier(goose.DefaultTablename, querier)
	if err != nil {
		return nil, err
	}

	files, err := io.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}

	check, err := queries.ReadFile("queries/validate_snapshot.sql")
	if err != nil {
		return nil, err
	}

	return &traceMigrator{
		migrator: &migrator{
			store:         store,
			files:         files,
			snapshotCheck: bytes.String(check),
		},
		tracer: tracer,
	}, nil
}

type migrator struct {
	store         database.Store
	files         io.FS
	snapshotCheck string
}

func (m *migrator) Migrate(ctx context.Context, db *sql.DB) error {
	provider, err := m.provider(db)
	if err != nil {
		return err
	}

	if _, err := compatibleVersion(ctx, provider); err != nil {
		return err
	}

	_, err = provider.Up(ctx)
	return err
}

func (m *migrator) ValidateSnapshot(ctx context.Context, db *sql.DB) error {
	// Inspect catalog metadata before Goose reads the snapshot's history relation.
	if err := m.validateTables(ctx, db, 1); err != nil {
		return err
	}

	provider, err := m.provider(db)
	if err != nil {
		return err
	}

	version, err := compatibleVersion(ctx, provider)
	if err != nil {
		return err
	}
	if version == 0 {
		return errors.New("migrate: snapshot has no applied storage schema")
	}

	if version > 1 {
		if err := m.validateTables(ctx, db, version); err != nil {
			return err
		}
	}

	// Goose reports gaps in applied history as errors. Later migrations can run after restore.
	_, err = provider.HasPending(ctx)
	return err
}

func (m *migrator) validateTables(ctx context.Context, db *sql.DB, version int64) error {
	var hasRequiredColumns, hasLogIDDefaults bool
	if err := db.QueryRowContext(ctx, m.snapshotCheck, version).Scan(&hasRequiredColumns, &hasLogIDDefaults); err != nil {
		return err
	}
	if !hasRequiredColumns {
		return errors.New("migrate: snapshot is missing required storage tables or columns")
	}
	if !hasLogIDDefaults {
		return errors.New("migrate: snapshot is missing required log ID defaults")
	}

	return nil
}

func (m *migrator) provider(db *sql.DB) (*goose.Provider, error) {
	return goose.NewProvider(goose.DialectCustom, db, m.files, goose.WithStore(m.store))
}

func compatibleVersion(ctx context.Context, provider *goose.Provider) (int64, error) {
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return 0, err
	}

	sources := provider.ListSources()
	target := sources[len(sources)-1].Version
	if version > target {
		return 0, fmt.Errorf("migrate: unsupported storage schema version %d (supported: %d)", version, target)
	}
	return version, nil
}
