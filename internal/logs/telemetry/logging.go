package telemetry

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/logs/v1"
)

// NewLoggingRepository wraps repo with diagnostics for writes, page queries, and expiration.
func NewLoggingRepository(repo storage.Repository, log *logger.Logger) storage.Repository {
	return &loggingRepository{Repository: repo, logger: log}
}

type loggingRepository struct {
	storage.Repository
	logger *logger.Logger
}

// Add keeps write diagnostics on stdout to prevent recursive exports.
func (r *loggingRepository) Add(ctx context.Context, req *v1.ExportLogsServiceRequest) (int, error) {
	count, err := r.Repository.Add(ctx, req)
	if err != nil {
		r.logger.Diagnose(ctx, logger.NewMessage("log export failed", err),
			logger.String("component", "logs"),
		)
		return count, err
	}

	r.logger.Diagnose(ctx, logger.NewText("log export committed"),
		logger.String("component", "logs"),
		logger.Int("records", count),
	)
	return count, nil
}

func (r *loggingRepository) List(ctx context.Context, query storage.Query) (*storage.Page, error) {
	started := time.Now()
	page, err := r.Repository.List(ctx, query)
	r.logQuery(ctx, started, page, err)
	return page, err
}

func (r *loggingRepository) ListWithActivity(ctx context.Context, query storage.Query) (*storage.Page, *storage.Activity, error) {
	started := time.Now()
	page, activity, err := r.Repository.ListWithActivity(ctx, query)
	r.logQuery(ctx, started, page, err)
	return page, activity, err
}

func (r *loggingRepository) logQuery(ctx context.Context, started time.Time, page *storage.Page, err error) {
	if err != nil {
		r.logger.Diagnose(ctx, logger.NewMessage("log query failed", err),
			logger.String("component", "logs"),
		)
		return
	}

	r.logger.Diagnose(ctx, logger.NewText("log query completed"),
		logger.String("component", "logs"),
		logger.Int("records", len(page.Logs)),
		logger.String("duration", time.Since(started).String()),
	)
}

func (r *loggingRepository) Expire(ctx context.Context, path string) (int64, error) {
	count, err := r.Repository.Expire(ctx, path)
	if err != nil {
		if ctx.Err() == nil {
			r.logger.Report(ctx, logger.NewMessage("log expiration failed", err), logger.String("component", "logs"))
		}
	} else if count > 0 {
		r.logger.Report(ctx, logger.NewText("expired logs removed"), logger.String("component", "logs"), logger.Int("records", int(count)))
	}
	return count, err
}
