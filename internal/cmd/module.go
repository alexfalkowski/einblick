package cmd

import (
	v1 "github.com/alexfalkowski/einblick/v2/internal/api/v1"
	"github.com/alexfalkowski/einblick/v2/internal/backup"
	"github.com/alexfalkowski/einblick/v2/internal/config"
	"github.com/alexfalkowski/einblick/v2/internal/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/health"
	"github.com/alexfalkowski/einblick/v2/internal/logs"
	"github.com/alexfalkowski/einblick/v2/internal/logs/transport/grpc"
	"github.com/alexfalkowski/einblick/v2/internal/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/migrate"
	"github.com/alexfalkowski/einblick/v2/internal/site"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v2/internal/traces"
	"github.com/alexfalkowski/go-service/v3/module"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes the server, configuration, database, health and telemetry receivers.
var Module = signal.Module(
	config.Module,
	logger.Module,
	duckdb.Module,
	// Run migrations before the backup worker starts and the transports serve requests.
	migrate.Module,
	logs.Module,
	backup.Module,
	module.Server,
	health.Module,
	// Register the log receiver after the shared gRPC TLS setup.
	grpc.Module,
	v1.Module,
	site.Module,
	metrics.Module,
	traces.Module,
)
