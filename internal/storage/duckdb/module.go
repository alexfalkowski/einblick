package duckdb

import (
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/backup"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/events"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/health"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/logs"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/migrate"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/traces"
	"github.com/alexfalkowski/go-service/v3/config"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module provides Einblick's DuckDB storage and its lifecycle. Restore runs
// before the live pool opens. Migrations run before backup work or listeners.
var Module = signal.Module(
	signal.Constructor(config.NewConfig[Config], serviceConfig, databaseConfig, backupConfig),
	sql.Module,
	migrate.Module,
	logs.Module,
	metrics.Module,
	traces.Module,
	events.Module,
	backup.Module,
	health.Module,
)
