package backup

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/time"
)

type loggingPublisher struct {
	publisher
	logger       *logger.Logger
	lastVerified time.Time
}

func (p *loggingPublisher) run(ctx context.Context) (publicationResult, error) {
	result, err := p.publisher.run(ctx)
	latest := result.latest
	if result.discoveryComplete || latest.After(p.lastVerified) {
		p.lastVerified = latest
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
