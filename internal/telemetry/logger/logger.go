package logger

import (
	"log/slog"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
)

// Logger preserves go-service's context metadata on requests and service events.
// Its methods are no-ops when logging is disabled.
type Logger struct {
	application *logger.Logger
	stdout      *logger.Logger
}

// NewLogger uses the configured stdout format or combines stdout with OTLP.
// It returns nil when logging is disabled. Go-service manages exporter shutdown.
func NewLogger(params logger.LoggerParams) (*Logger, error) {
	configured, err := logger.NewLogger(params)
	if err != nil || configured == nil {
		return nil, err
	}
	if params.Config.GetKind() != "otlp" {
		return &Logger{application: configured, stdout: configured}, nil
	}

	stdout := *configured
	stdout.Logger = logger.NewDiagnosticLogger(params.Config)
	// Keep process-wide diagnostics out of the OTLP export path.
	slog.SetDefault(stdout.Logger)
	configured.Logger = slog.New(slog.NewMultiHandler(stdout.Handler(), configured.Handler()))
	return &Logger{application: configured, stdout: &stdout}, nil
}

// Report writes a service outcome to stdout and sends a best-effort copy to the
// configured OTLP destination. Use it for events suitable for retention, such as backup verification.
func (l *Logger) Report(ctx context.Context, msg Message, attrs ...Attr) {
	if l != nil {
		l.application.Log(ctx, msg, attrs...)
	}
}

// Diagnose writes request diagnostics to stdout only. Use it for ingestion and
// queries to keep caller metadata local and prevent recursive exports.
func (l *Logger) Diagnose(ctx context.Context, msg Message, attrs ...Attr) {
	if l != nil {
		l.stdout.Log(ctx, msg, attrs...)
	}
}
