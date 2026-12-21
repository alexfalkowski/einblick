package cmd

import (
	v1 "github.com/alexfalkowski/einblick/v3/internal/api/v1"
	"github.com/alexfalkowski/einblick/v3/internal/config"
	"github.com/alexfalkowski/einblick/v3/internal/events"
	"github.com/alexfalkowski/einblick/v3/internal/logs"
	"github.com/alexfalkowski/einblick/v3/internal/metrics"
	"github.com/alexfalkowski/einblick/v3/internal/site"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb"
	"github.com/alexfalkowski/einblick/v3/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v3/internal/traces"
	"github.com/alexfalkowski/einblick/v3/internal/transport/grpc"
	"github.com/alexfalkowski/go-service/v3/module"
	"github.com/alexfalkowski/go-signal/v2"
)

// Module composes the server with its storage backend, telemetry receivers, API and site.
var Module = signal.Module(
	config.Module,
	logger.Module,
	duckdb.Module,
	module.Server,
	grpc.Module,
	// Register the receivers after the shared gRPC TLS setup.
	logs.Module,
	v1.Module,
	site.Module,
	metrics.Module,
	traces.Module,
	events.Module,
)
