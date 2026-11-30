package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Run restores a missing database before DuckDB opens the live file. On success
// it returns the capture time, or zero when no restore was needed or available.
func (r *Restore) Run(ctx context.Context) (time.Time, error) {
	captured, err := r.snapshots.Run(ctx)
	if err == nil && !captured.IsZero() {
		r.logger.Report(ctx, logger.NewText("DuckDB snapshot restored"),
			logger.String("component", "backup"),
			logger.String("captured_at", captured.Format(time.RFC3339Nano)),
		)
	}
	return captured, err
}

// PublishDue runs snapshot publication and reports its outcome. Call it serially
// and close the publisher after the last call, or let a Worker own its lifecycle.
func (p *Publisher) PublishDue(ctx context.Context) (PublicationResult, error) {
	result, err := p.snapshots.PublishDue(ctx)
	p.log(ctx, result, err)
	return result, err
}

func (p *Publisher) log(ctx context.Context, result PublicationResult, err error) {
	if result.DiscoveryComplete || result.LatestCapture.After(p.lastVerified) {
		p.lastVerified = result.LatestCapture
	}
	if result.ExpirationErr != nil && ctx.Err() == nil {
		p.logger.Report(ctx, logger.NewMessage("log expiration skipped", result.ExpirationErr), logger.String("component", "backup"))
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
		logger.String("captured_at", result.LatestCapture.Format(time.RFC3339Nano)),
		logger.String("age", time.Since(result.LatestCapture).String()),
	)
}
