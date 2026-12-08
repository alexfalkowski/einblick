package health

import (
	"github.com/alexfalkowski/einblick/v2/internal/health"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/go-health/v2/checker"
	"github.com/alexfalkowski/go-health/v2/server"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Register adds DuckDB connectivity to the shared service probes.
func Register(name env.Name, srv *server.Server, cfg *health.Config, db *sql.DB) error {
	database := server.NewRegistration("duckdb", cfg.Duration.Duration(), &databaseChecker{db: db, timeout: cfg.Timeout})
	return health.Register(name, srv, cfg, database)
}

type databaseChecker struct {
	db      *sql.DB
	timeout time.Duration
}

func (c *databaseChecker) Check(ctx context.Context) error {
	return checker.NewDBChecker(c.db.DB, c.timeout.Duration()).Check(ctx)
}
