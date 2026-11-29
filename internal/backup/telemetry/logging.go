package telemetry

import (
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLoggingRestore adapts a restore operation to a startup hook with diagnostics.
func NewLoggingRestore(run func(context.Context) (time.Time, error), log *logger.Logger) *LoggingRestore {
	return &LoggingRestore{run: run, logger: log}
}

// LoggingRestore runs startup recovery and reports its outcome.
type LoggingRestore struct {
	run    func(context.Context) (time.Time, error)
	logger *logger.Logger
}

// Run executes the restore as a startup hook and logs the capture time when a snapshot is restored.
func (r *LoggingRestore) Run(ctx context.Context) error {
	captured, err := r.run(ctx)
	if err != nil {
		return errors.Prefix("DuckDB restore failed", err)
	}
	if !captured.IsZero() {
		r.logger.Report(ctx, logger.NewText("DuckDB snapshot restored"),
			logger.String("component", "backup"),
			logger.String("captured_at", captured.Format(time.RFC3339Nano)),
		)
	}
	return nil
}

// NewPublicationLogger prepares a logger for one worker's publication attempts.
func NewPublicationLogger(log *logger.Logger) *PublicationLogger {
	return &PublicationLogger{logger: log}
}

// PublicationLogger tracks the last verified capture time across a worker's publication attempts.
type PublicationLogger struct {
	logger       *logger.Logger
	lastVerified time.Time
}

// Log records an attempt's outcome and includes the last verified capture on failure.
func (p *PublicationLogger) Log(ctx context.Context, latest time.Time, discoveryComplete bool, expirationErr, err error) {
	if discoveryComplete || latest.After(p.lastVerified) {
		p.lastVerified = latest
	}
	if expirationErr != nil && ctx.Err() == nil {
		p.logger.Report(ctx, logger.NewMessage("log expiration skipped", expirationErr), logger.String("component", "backup"))
	}
	if err != nil {
		if ctx.Err() == nil {
			attrs := []logger.Attr{logger.String("component", "backup")}
			if !p.lastVerified.IsZero() {
				attrs = append(attrs,
					logger.String("last_verified_at", p.lastVerified.Format(time.RFC3339Nano)),
					logger.String("last_verified_age", time.Since(p.lastVerified).String()),
				)
			}
			p.logger.Report(ctx, logger.NewMessage("DuckDB backup failed", err), attrs...)
		}
		return
	}

	p.logger.Report(ctx, logger.NewText("DuckDB backup verified"),
		logger.String("component", "backup"),
		logger.String("captured_at", latest.Format(time.RFC3339Nano)),
		logger.String("age", time.Since(latest).String()),
	)
}
