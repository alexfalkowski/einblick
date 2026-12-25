package cmd

import (
	v1 "github.com/alexfalkowski/einblick/v2/internal/api/v1"
	"github.com/alexfalkowski/einblick/v2/internal/config"
	"github.com/alexfalkowski/einblick/v2/internal/events"
	"github.com/alexfalkowski/einblick/v2/internal/logs"
	"github.com/alexfalkowski/einblick/v2/internal/metrics"
	"github.com/alexfalkowski/einblick/v2/internal/site"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v2/internal/traces"
	"github.com/alexfalkowski/einblick/v2/internal/transport/grpc"
	"github.com/alexfalkowski/go-service/v4/module"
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
