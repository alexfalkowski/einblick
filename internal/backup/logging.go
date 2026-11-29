package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
)

type loggingRecovery struct {
	recovery *recovery
	logger   *logger.Logger
}

func (r *loggingRecovery) restore(ctx context.Context) error {
	restored, err := r.recovery.restore(ctx)
	if err != nil {
		return errors.Prefix("DuckDB restore failed", err)
	}
	if !restored.captured.IsZero() {
		r.logger.Log(ctx, logger.NewText("DuckDB snapshot restored"),
			logger.String("component", "backup"),
			logger.String("captured_at", restored.captured.Format(time.RFC3339Nano)),
		)
	}
	return nil
}

type loggingPublisher struct {
	publisher
	logger       *logger.Logger
	lastVerified time.Time
}

func (p *loggingPublisher) publishDue(ctx context.Context) (publicationResult, error) {
	result, err := p.publisher.publishDue(ctx)
	latest := result.latestCapture
	if result.discoveryComplete || latest.After(p.lastVerified) {
		p.lastVerified = latest
	}
	if result.expirationErr != nil && ctx.Err() == nil {
		p.logger.Log(ctx, logger.NewMessage("log expiration skipped", result.expirationErr), logger.String("component", "backup"))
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
			p.logger.Log(ctx, logger.NewMessage("DuckDB backup failed", err), attrs...)
		}
		return result, err
	}

	p.logger.Log(ctx, logger.NewText("DuckDB backup verified"),
		logger.String("component", "backup"),
		logger.String("captured_at", latest.Format(time.RFC3339Nano)),
		logger.String("age", time.Since(latest).String()),
	)

	return result, nil
}
