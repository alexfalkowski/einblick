package migrate

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
)

// NewTracer obtains the migration-scoped tracer from go-service's global provider.
func NewTracer() Tracer {
	return tracer.GetProvider().Tracer("github.com/pressly/goose/v3/sql")
}

// Tracer gives the migration tracer a distinct type for go-signal registration.
type Tracer tracer.Tracer

type traceMigrator struct {
	// migrator applies schema changes and validates staged snapshots.
	migrator Migrator

	// tracer starts the span that groups the startup migration's DuckDB operations.
	tracer Tracer
}

// Migrate traces the schema check and any pending migrations together, passing
// the span context through to the underlying migrator.
func (m *traceMigrator) Migrate(ctx context.Context, db *sql.DB) error {
	ctx, span := m.tracer.Start(ctx, "sql.duckdb.migrate", tracer.WithNewRoot())
	defer span.End()

	if err := m.migrator.Migrate(ctx, db); err != nil {
		span.RecordError(err)
		span.SetStatus(tracer.StatusCodeError, err.Error())
		return err
	}

	return nil
}

// ValidateSnapshot forwards validation with the caller's context.
func (m *traceMigrator) ValidateSnapshot(ctx context.Context, db *sql.DB) error {
	return m.migrator.ValidateSnapshot(ctx, db)
}
