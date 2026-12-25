package traces

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

type loggingRepository struct {
	// Repository performs the operations whose outcomes are logged.
	Repository
	logger *logger.Logger
}

func (r *loggingRepository) Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (storage.SpanCounts, error) {
	counts, err := r.Repository.Add(ctx, req)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("trace export failed", sql.SafeError(err)),
			logger.String("component", "traces"),
		)
		return counts, err
	}

	if !counts.IsEmpty() {
		r.logger.Summarize(ctx, "trace export completed",
			logger.String("component", "traces"), logger.Int("stored", counts.Stored),
			logger.Int("replayed", counts.Replayed), logger.Int("rejected", counts.Rejected()),
		)
	}
	return counts, nil
}

func (r *loggingRepository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	count, err := r.Repository.Expire(ctx, path, cutoff)
	if err != nil && ctx.Err() == nil {
		r.logger.Log(ctx, logger.NewMessage("span expiration failed", err),
			logger.String("component", "traces"),
		)
	}
	if count > 0 {
		r.logger.Log(ctx, logger.NewText("expired spans removed"),
			logger.String("component", "traces"),
			logger.Int("records", int(count)),
		)
	}
	return count, err
}

func (r *loggingRepository) List(ctx context.Context, search storage.Search) (*storage.TraceSummaries, error) {
	started := time.Now()
	summaries, err := r.Repository.List(ctx, search)
	if err != nil {
		r.logQueryError(ctx, started, err)
		return nil, err
	}
	r.logQuery(ctx, started, len(summaries.Rows))
	return summaries, nil
}

func (r *loggingRepository) ListWithActivity(ctx context.Context, s storage.Search) (*storage.TraceSummaries, *query.Activity, error) {
	started := time.Now()
	summaries, activity, err := r.Repository.ListWithActivity(ctx, s)
	if err != nil {
		r.logQueryError(ctx, started, err)
		return nil, nil, err
	}
	r.logQuery(ctx, started, len(summaries.Rows))
	return summaries, activity, nil
}

func (r *loggingRepository) Activity(ctx context.Context, filters storage.Search) (*query.Activity, error) {
	started := time.Now()
	buckets, err := r.Repository.Activity(ctx, filters)
	if err != nil {
		r.logger.Log(ctx, logger.NewMessage("trace activity query failed", sql.SafeError(err)),
			logger.String("component", "traces"),
			logger.String("duration", time.Since(started).String()),
		)
		return nil, err
	}

	r.logger.Summarize(ctx, "trace activity query completed",
		logger.String("component", "traces"),
		logger.String("query_duration", time.Since(started).String()),
	)
	return buckets, nil
}

func (r *loggingRepository) Get(ctx context.Context, traceID string) (*storage.Trace, error) {
	started := time.Now()
	result, err := r.Repository.Get(ctx, traceID)
	if err != nil {
		r.logQueryError(ctx, started, err)
		return nil, err
	}

	// A full trace page also searches for traces in the same request.
	r.logger.Summarize(ctx, "trace query completed",
		logger.String("component", "traces"), logger.Int("spans", len(result.Spans)),
		logger.String("lookup_duration", time.Since(started).String()),
	)
	return result, nil
}

func (r *loggingRepository) logQueryError(ctx context.Context, started time.Time, err error) {
	r.logger.Log(ctx, logger.NewMessage("trace query failed", err),
		logger.String("component", "traces"),
		logger.String("duration", time.Since(started).String()),
	)
}

func (r *loggingRepository) logQuery(ctx context.Context, started time.Time, count int) {
	r.logger.Summarize(ctx, "trace query completed",
		logger.String("component", "traces"), logger.Int("records", count),
		logger.String("query_duration", time.Since(started).String()),
	)
}
