package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

type loggingRepository struct {
	Repository
	logger *logger.Logger
}

func (r *loggingRepository) Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error) {
	counts, err := r.Repository.Add(ctx, req)
	if err != nil {
		// DuckDB errors can include values from the incoming spans.
		r.logger.Diagnose(ctx, logger.NewMessage("trace export failed", errors.New("local persistence failed")),
			logger.String("component", "traces"),
		)
		return counts, err
	}
	if counts != (SpanCounts{}) {
		r.logger.Diagnose(ctx, logger.NewText("trace export completed"),
			logger.String("component", "traces"), logger.Int("stored", counts.Stored),
			logger.Int("replayed", counts.Replayed), logger.Int("rejected", counts.Rejected()),
		)
	}
	return counts, nil
}

func (r *loggingRepository) Expire(ctx context.Context, path string, cutoff time.Time) (int64, error) {
	count, err := r.Repository.Expire(ctx, path, cutoff)
	if err != nil && ctx.Err() == nil {
		r.logger.Report(ctx, logger.NewMessage("span expiration failed", err),
			logger.String("component", "traces"),
		)
	}
	if count > 0 {
		r.logger.Report(ctx, logger.NewText("expired spans removed"),
			logger.String("component", "traces"),
			logger.Int("records", int(count)),
		)
	}
	return count, err
}
