package backup

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	logs "github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	metrics "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	traces "github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewRetention prepares telemetry expiration for the configured event-time window.
// Pass the same value to NewWorker and NewSnapshotPublisher.
func NewRetention(logs logs.Repository, traces traces.Repository, metrics metrics.Repository, queries *query.Config) *Retention {
	return &Retention{logs: logs, traces: traces, metrics: metrics, queries: queries}
}

// Retention expires telemetry locally or against a verified snapshot.
type Retention struct {
	// logs expires log records under the shared retention cutoff.
	logs logs.Repository

	// traces expires spans under the shared retention cutoff.
	traces traces.Repository

	// metrics expires metric points under the shared retention cutoff.
	metrics metrics.Repository

	// queries supplies the retention window used to calculate the cutoff.
	queries *query.Config
}

// Expire removes old telemetry covered by the verified local snapshot at snapshotPath.
// With backups disabled, pass an empty path to expire records by event time alone.
// Each repository reports its own expiration failures.
func (r *Retention) Expire(ctx context.Context, snapshotPath string) {
	cutoff := r.queries.RetentionStart(time.Now())
	_, _ = r.logs.Expire(ctx, snapshotPath)
	_, _ = r.traces.Expire(ctx, snapshotPath, cutoff)
	_, _ = r.metrics.Expire(ctx, snapshotPath, cutoff)
}
