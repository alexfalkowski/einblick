package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	logs "github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	traces "github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewRetention prepares log and span expiration for the configured event-time window.
// Pass the same value to NewWorker and NewSnapshotPublisher.
func NewRetention(logs logs.Repository, traces traces.Repository, queries *query.Config) *Retention {
	return &Retention{logs: logs, traces: traces, queries: queries}
}

// Retention expires logs and spans locally or against a verified snapshot.
type Retention struct {
	logs    logs.Repository
	traces  traces.Repository
	queries *query.Config
}

// Expire removes old logs and spans covered by the verified local snapshot at snapshotPath.
// With backups disabled, pass an empty path to expire records by event time alone.
// Each repository reports its own expiration failures.
func (r *Retention) Expire(ctx context.Context, snapshotPath string) {
	cutoff := r.queries.RetentionStart(time.Now())
	_, _ = r.logs.Expire(ctx, snapshotPath)
	_, _ = r.traces.Expire(ctx, snapshotPath, cutoff)
}
