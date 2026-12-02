package health

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/go-health/v2/checker"
	"github.com/alexfalkowski/go-health/v2/server"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/health"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Register installs the service checks and the HTTP and gRPC observers before
// the listeners start. DuckDB must be open when the database check runs.
func Register(name env.Name, srv *server.Server, cfg *Config, db *duckdb.DB) error {
	regs := health.Registrations{
		server.NewRegistration("noop", cfg.Duration.Duration(), checker.NewNoopChecker()),
		server.NewOnlineRegistration(cfg.Timeout.Duration(), cfg.Duration.Duration()),
		server.NewRegistration("duckdb", cfg.Duration.Duration(), &databaseChecker{db: db, timeout: cfg.Timeout}),
	}

	service := name.String()
	srv.Register(service, regs...)
	if err := srv.Observe(service, "healthz", "online", "duckdb"); err != nil {
		return err
	}
	if err := srv.Observe(service, "livez", "noop"); err != nil {
		return err
	}
	if err := srv.Observe(service, "readyz", "duckdb"); err != nil {
		return err
	}
	return srv.Observe(service, "grpc", "duckdb")
}

type databaseChecker struct {
	db      *duckdb.DB
	timeout time.Duration
}

func (c *databaseChecker) Check(ctx context.Context) error {
	ctx = telemetry.WithRequestExcluded(ctx)
	return checker.NewDBChecker(c.db.DB, c.timeout.Duration()).Check(ctx)
}
