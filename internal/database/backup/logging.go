package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Run reports successful restore outcomes before DuckDB opens the live file.
func (r *Restore) Run(ctx context.Context) (RestoreOutcome, error) {
	outcome, err := r.snapshots.Run(ctx)
	if err != nil {
		return outcome, err
	}

	switch {
	case outcome.NoCompletedSnapshot:
		r.logger.Report(ctx, logger.NewText("No completed DuckDB snapshot found in R2"), logger.String("component", "backup"))
	case !outcome.CapturedAt.IsZero():
		r.logger.Report(ctx, logger.NewText("DuckDB snapshot restored"),
			logger.String("component", "backup"),
			logger.String("captured_at", outcome.CapturedAt.Format(time.RFC3339Nano)),
		)
	}
	return outcome, nil
}

// PublishDue traces and reports snapshot publication. It returns the capture time
// from [SnapshotPublisher.PublishDue] for scheduling. Call it serially and close
// the publisher after the last call, or let a Worker own its lifecycle.
func (p *Publisher) PublishDue(ctx context.Context) (time.Time, error) {
	ctx, span := p.tracer.Start(ctx, "sql.duckdb.backup", tracer.WithNewRoot())
	defer span.End()

	var expirationErr error
	captured, err := p.snapshots.publishDue(ctx, func(ctx context.Context, snapshot Snapshot) error {
		err := p.snapshots.expireCoveredRows(ctx, snapshot)
		expirationErr = errors.Join(expirationErr, err)
		return err
	})

	if expirationErr != nil && ctx.Err() == nil {
		p.logger.Report(ctx, logger.NewMessage("log expiration skipped", expirationErr), logger.String("component", "backup"))
	}
	if err != nil {
		span.RecordError(err)
		span.SetStatus(tracer.StatusCodeError, err.Error())
		if ctx.Err() == nil {
			attrs := []logger.Attr{logger.String("component", "backup")}
			if !captured.IsZero() {
				attrs = append(attrs,
					logger.String("last_verified_at", captured.Format(time.RFC3339Nano)),
					logger.String("last_verified_age", time.Since(captured).String()),
				)
			}
			p.logger.Report(ctx, logger.NewMessage("DuckDB backup failed", err), attrs...)
		}
		return captured, err
	}

	verifiedAt := p.snapshots.lastVerified
	p.logger.Report(ctx, logger.NewText("DuckDB backup verified"),
		logger.String("component", "backup"),
		logger.String("captured_at", verifiedAt.Format(time.RFC3339Nano)),
		logger.String("age", time.Since(verifiedAt).String()),
	)
	return captured, nil
}
