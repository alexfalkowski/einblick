package health

import (
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/go-health/v2/checker"
	"github.com/alexfalkowski/go-health/v2/server"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/env"
	"github.com/alexfalkowski/go-service/v3/health"
	"github.com/alexfalkowski/go-service/v3/time"
)

func register(name env.Name, srv *server.Server, cfg *Config, db *duckdb.DB) {
	regs := health.Registrations{
		server.NewRegistration("noop", cfg.Duration.Duration(), checker.NewNoopChecker()),
		server.NewOnlineRegistration(cfg.Timeout.Duration(), cfg.Duration.Duration()),
		server.NewRegistration("duckdb", cfg.Duration.Duration(), &databaseChecker{db: db, timeout: cfg.Timeout}),
	}

	srv.Register(name.String(), regs...)
}

func httpHealthObserver(name env.Name, server *server.Server) error {
	return server.Observe(name.String(), "healthz", "online", "duckdb")
}

func httpLivenessObserver(name env.Name, server *server.Server) error {
	return server.Observe(name.String(), "livez", "noop")
}

func httpReadinessObserver(name env.Name, server *server.Server) error {
	return server.Observe(name.String(), "readyz", "duckdb")
}

func grpcObserver(name env.Name, server *server.Server) error {
	return server.Observe(name.String(), "grpc", "duckdb")
}

type databaseChecker struct {
	db      *duckdb.DB
	timeout time.Duration
}

func (c *databaseChecker) Check(ctx context.Context) error {
	return checker.NewDBChecker(c.db.DB, c.timeout.Duration()).Check(ctx)
}
