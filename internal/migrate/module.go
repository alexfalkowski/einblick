package migrate

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module registers schema recovery before transport startup. The duckdb package
// opens and closes the shared connection; the migrator never closes it.
var Module = signal.Module(
	signal.Constructor(NewQuerier, NewMigrator),
	signal.Register(register),
)

func register(lc signal.Lifecycle, migrator *Migrator, db *duckdb.DB) {
	lc.Append(signal.Hook{
		OnStart: func(ctx context.Context) error {
			return migrator.Migrate(ctx, db.DB)
		},
	})
}
