package events

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
)

type loggingRepository struct {
	// Repository performs the operations whose outcomes are logged.
	Repository
	logger *logger.Logger
}

func (r *loggingRepository) Add(ctx context.Context, event storage.Event) error {
	err := r.Repository.Add(ctx, event)
	if err != nil && !errors.Is(err, storage.ErrIdentityConflict) {
		r.logger.Log(ctx, logger.NewMessage("deployment event write failed", sql.SafeError(err)),
			logger.String("component", "events"))
	}
	return err
}

func (r *loggingRepository) List(ctx context.Context, filters storage.Query) (*storage.Events, error) {
	started := time.Now()
	events, err := r.Repository.List(ctx, filters)
	r.logQuery(ctx, events, err, started)
	return events, err
}

func (r *loggingRepository) ListWithActivity(ctx context.Context, filters storage.Query) (*storage.Events, *query.Activity, error) {
	started := time.Now()
	events, activity, err := r.Repository.ListWithActivity(ctx, filters)
	r.logQuery(ctx, events, err, started)
	return events, activity, err
}

func (r *loggingRepository) logQuery(ctx context.Context, events *storage.Events, err error, started time.Time) {
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("deployment event query failed", sql.SafeError(err)),
			logger.String("component", "events"), logger.String("duration", time.Since(started).String()))
		return
	}

	r.logger.Log(ctx, logger.NewText("deployment event query completed"),
		logger.String("component", "events"), logger.Int("records", len(events.Events)),
		logger.String("duration", time.Since(started).String()))
}

func (r *loggingRepository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	count, err := r.Repository.Expire(ctx, path, cutoff)
	switch {
	case err != nil && ctx.Err() == nil:
		r.logger.Log(ctx, logger.NewMessage("event expiration failed", sql.SafeError(err)),
			logger.String("component", "events"))
	case err == nil && count > 0:
		r.logger.Log(ctx, logger.NewText("expired events removed"),
			logger.String("component", "events"), logger.Int("records", int(count)))
	}
	return count, err
}
