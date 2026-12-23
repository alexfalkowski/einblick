package logger

import (
	"log/slog"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
)

// NewLogger mirrors application logs from the configured OTLP logger to stdout.
// Go-service manages exporter shutdown.
func NewLogger(params logger.LoggerParams) (*Logger, error) {
	configured, err := logger.NewLogger(params)
	if err != nil || configured == nil {
		return nil, err
	}

	stdout := *configured
	stdout.Logger = logger.NewDiagnosticLogger(params.Config)
	// Keep process-wide diagnostics out of the OTLP export path.
	slog.SetDefault(stdout.Logger)
	configured.Logger = slog.New(slog.NewMultiHandler(stdout.Handler(), configured.Handler()))
	return &Logger{application: configured, stdout: &stdout}, nil
}

// Logger writes operation logs to stdout and OTLP.
type Logger struct {
	application *logger.Logger
	stdout      *logger.Logger
}

// Summarize adds fields to the current request. Without an operation, including
// on marked self-exports, it writes a standalone diagnostic through Log.
func (l *Logger) Summarize(ctx context.Context, text string, attrs ...Attr) {
	if l == nil {
		return
	}
	if logger.HasOperation(ctx) {
		logger.Add(ctx, attrs...)
		return
	}
	l.Log(ctx, NewText(text), attrs...)
}

// Log writes to stdout and OTLP. Excluded requests write only to stdout.
// A nil logger leaves logging disabled.
func (l *Logger) Log(ctx context.Context, msg Message, attrs ...Attr) {
	if l == nil {
		return
	}
	if telemetry.IsRequestExcluded(ctx) {
		l.stdout.Log(ctx, msg, attrs...)
	} else {
		l.application.Log(ctx, msg, attrs...)
	}
}
