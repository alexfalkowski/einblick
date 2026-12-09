package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

type loggingRepository struct {
	// Repository performs the operations whose outcomes are logged.
	Repository

	logger *logger.Logger
}

func (r *loggingRepository) Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (storage.PointCounts, error) {
	counts, err := r.Repository.Add(ctx, req)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("metric export failed", sql.SafeError(err)),
			logger.String("component", "metrics"),
		)
		return counts, err
	}

	if !counts.IsEmpty() {
		r.logger.Log(ctx, logger.NewText("metric export completed"),
			logger.String("component", "metrics"),
			logger.Int("stored", counts.Stored),
			logger.Int("replayed", counts.Replayed),
			logger.Int("rejected", counts.Rejected()),
		)
	}
	return counts, nil
}

func (r *loggingRepository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	count, err := r.Repository.Expire(ctx, path, cutoff)
	if err != nil && ctx.Err() == nil {
		r.logger.Log(ctx, logger.NewMessage("metric point expiration failed", err),
			logger.String("component", "metrics"),
		)
	}

	if count > 0 {
		r.logger.Log(ctx, logger.NewText("expired metric points removed"),
			logger.String("component", "metrics"),
			logger.Int("records", int(count)),
		)
	}
	return count, err
}

func (r *loggingRepository) Query(ctx context.Context, filters storage.MetricQuery) (*storage.MetricSeries, error) {
	started := time.Now()
	result, err := r.Repository.Query(ctx, filters)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("metric query failed", err),
			logger.String("component", "metrics"),
			logger.String("duration", time.Since(started).String()),
		)
		return nil, err
	}

	r.logger.Log(ctx, logger.NewText("metric query completed"),
		logger.String("component", "metrics"),
		logger.Int("series", len(result.Series)),
		logger.String("duration", time.Since(started).String()),
	)
	return result, nil
}

func (r *loggingRepository) List(ctx context.Context, filters storage.ListQuery) (*storage.Instruments, error) {
	started := time.Now()
	result, err := r.Repository.List(ctx, filters)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("metric discovery failed", err),
			logger.String("component", "metrics"),
			logger.String("duration", time.Since(started).String()),
		)
		return nil, err
	}

	r.logger.Log(ctx, logger.NewText("metric discovery completed"),
		logger.String("component", "metrics"),
		logger.Int("metrics", len(result.Metrics)),
		logger.String("duration", time.Since(started).String()),
	)
	return result, nil
}

func (r *loggingRepository) ServiceMetrics(ctx context.Context, filters storage.ServiceQuery) (*storage.ServiceMetrics, error) {
	started := time.Now()
	result, err := r.Repository.ServiceMetrics(ctx, filters)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("service metrics query failed", err),
			logger.String("component", "metrics"),
			logger.String("queried_service", filters.Service),
			logger.String("query_range", filters.EndTime.Sub(filters.StartTime).String()),
			logger.String("duration", time.Since(started).String()),
		)
		return nil, err
	}

	r.logger.Log(ctx, logger.NewText("service metrics query completed"),
		logger.String("component", "metrics"),
		logger.String("duration", time.Since(started).String()),
	)
	return result, nil
}
