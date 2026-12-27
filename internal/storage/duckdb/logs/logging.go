package logs

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/logs/v1"
)

type loggingRepository struct {
	// Repository performs the operations whose outcomes are logged.
	Repository
	logger *logger.Logger
}

func (r *loggingRepository) Add(ctx context.Context, req *v1.ExportLogsServiceRequest) (int, error) {
	count, err := r.Repository.Add(ctx, req)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("log export failed", err),
			logger.String("component", "logs"),
		)
		return count, err
	}

	r.logger.Summarize(ctx, "log export committed",
		logger.String("component", "logs"),
		logger.Int("records", count),
	)
	return count, nil
}

func (r *loggingRepository) List(ctx context.Context, query storage.Query) (*storage.LogRecords, error) {
	started := time.Now()
	records, err := r.Repository.List(ctx, query)
	r.logQuery(ctx, started, records, err)
	return records, err
}

func (r *loggingRepository) ListWithActivity(ctx context.Context, query storage.Query) (*storage.LogRecords, *query.Activity, error) {
	started := time.Now()
	records, activity, err := r.Repository.ListWithActivity(ctx, query)
	r.logQuery(ctx, started, records, err)
	return records, activity, err
}

func (r *loggingRepository) Activity(ctx context.Context, filters storage.Query) (*query.Activity, error) {
	started := time.Now()
	buckets, err := r.Repository.Activity(ctx, filters)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("log activity query failed", sql.SafeError(err)),
			logger.String("component", "logs"),
			logger.String("duration", time.Since(started).String()),
		)
		return nil, err
	}

	r.logger.Summarize(ctx, "log activity query completed",
		logger.String("component", "logs"),
		logger.String("query_duration", time.Since(started).String()),
	)
	return buckets, nil
}

func (r *loggingRepository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	count, err := r.Repository.Expire(ctx, path, cutoff)
	if err != nil && ctx.Err() == nil {
		r.logger.Log(ctx, logger.NewMessage("log expiration failed", err),
			logger.String("component", "logs"),
		)
	}
	if count > 0 {
		r.logger.Log(ctx, logger.NewText("expired logs removed"),
			logger.String("component", "logs"),
			logger.Int("records", int(count)),
		)
	}
	return count, err
}

func (r *loggingRepository) logQuery(ctx context.Context, started time.Time, records *storage.LogRecords, err error) {
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("log query failed", err),
			logger.String("component", "logs"),
		)
		return
	}

	r.logger.Summarize(ctx, "log query completed",
		logger.String("component", "logs"),
		logger.Int("records", len(records.Logs)),
		logger.String("query_duration", time.Since(started).String()),
	)
}
