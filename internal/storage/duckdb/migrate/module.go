package migrate

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module registers schema migration before the transports start. The sql
// package owns the shared database connection.
var Module = signal.Module(
	signal.Constructor(NewQuerier, NewMigrator, NewTracer),
	signal.Register(Register),
)

// Register adds the startup migration hook for the live DuckDB pool. Call it
// after DuckDB registers its startup ping so migration runs after the ping.
func Register(lc signal.Lifecycle, migrator Migrator, db *sql.DB) {
	lc.Append(signal.Hook{
		OnStart: func(ctx context.Context) error {
			return migrator.Migrate(ctx, db.DB)
		},
	})
}
