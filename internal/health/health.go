package health

import (
	"github.com/alexfalkowski/go-health/v2/checker"
	"github.com/alexfalkowski/go-health/v2/server"
	"github.com/alexfalkowski/go-service/v3/env"
)

// Register installs the service checks and the HTTP and gRPC observers before
// the listeners start. The backend supplies its database check.
func Register(name env.Name, srv *server.Server, cfg *Config, database *server.Registration) error {
	regs := []*server.Registration{
		server.NewRegistration("noop", cfg.Duration.Duration(), checker.NewNoopChecker()),
		server.NewOnlineRegistration(cfg.Timeout.Duration(), cfg.Duration.Duration()),
		database,
	}

	service := name.String()
	srv.Register(service, regs...)
	if err := srv.Observe(service, "healthz", "online", database.Name); err != nil {
		return err
	}
	if err := srv.Observe(service, "livez", "noop"); err != nil {
		return err
	}
	if err := srv.Observe(service, "readyz", database.Name); err != nil {
		return err
	}
	return srv.Observe(service, "grpc", database.Name)
}
