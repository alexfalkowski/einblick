package backup

import (
	"github.com/alexfalkowski/einblick/v3/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewTracer obtains the backup-scoped tracer from go-service's global provider.
func NewTracer() Tracer {
	return tracer.GetProvider().Tracer("github.com/alexfalkowski/einblick/duckdb/backup")
}

// Tracer gives the backup tracer a distinct type for go-signal registration.
type Tracer tracer.Tracer

type telemetryRestorer struct {
	restorer Restorer
	logger   *logger.Logger
}

func (r *telemetryRestorer) Run(ctx context.Context) (RestoreOutcome, error) {
	outcome, err := r.restorer.Run(ctx)
	if err != nil {
		return outcome, err
	}

	switch {
	case outcome.NoCompletedSnapshot:
		r.logger.Log(ctx, logger.NewText("No completed DuckDB snapshot found in R2"), logger.String("component", "backup"))
	case !outcome.CapturedAt.IsZero():
		r.logger.Log(ctx, logger.NewText("DuckDB snapshot restored"),
			logger.String("component", "backup"),
			logger.String("captured_at", outcome.CapturedAt.Format(time.RFC3339Nano)),
		)
	}
	return outcome, nil
}

type telemetryPublisher struct {
	// Publisher runs the traced publication and handles Close directly.
	Publisher
	tracer Tracer
	logger *logger.Logger
}

func (p *telemetryPublisher) PublishDue(ctx context.Context) (PublicationOutcome, error) {
	ctx, span := p.tracer.Start(ctx, "sql.duckdb.backup", tracer.WithNewRoot())
	defer span.End()

	outcome, err := p.Publisher.PublishDue(ctx)

	if outcome.ExpirationErr != nil && ctx.Err() == nil {
		p.logger.Log(ctx, logger.NewMessage("log expiration skipped", outcome.ExpirationErr), logger.String("component", "backup"))
	}

	verifiedAt := outcome.LastVerifiedAt
	if err != nil {
		span.RecordError(err)
		span.SetStatus(tracer.StatusCodeError, err.Error())
		if ctx.Err() == nil {
			attrs := []logger.Attr{logger.String("component", "backup")}
			if !verifiedAt.IsZero() {
				attrs = append(attrs,
					logger.String("last_verified_at", verifiedAt.Format(time.RFC3339Nano)),
					logger.String("last_verified_age", time.Since(verifiedAt).String()),
				)
			}
			p.logger.Log(ctx, logger.NewMessage("DuckDB backup failed", err), attrs...)
		}
		return outcome, err
	}

	p.logger.Log(ctx, logger.NewText("DuckDB backup verified"),
		logger.String("component", "backup"),
		logger.String("captured_at", verifiedAt.Format(time.RFC3339Nano)),
		logger.String("age", time.Since(verifiedAt).String()),
	)
	return outcome, nil
}
