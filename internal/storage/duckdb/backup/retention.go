package backup

import (
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/events"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/logs"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/metrics"
	"github.com/alexfalkowski/einblick/v3/internal/storage/duckdb/traces"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	"github.com/alexfalkowski/go-signal/v2"
)

// RetentionParams supplies the signal repositories and retention settings.
type RetentionParams struct {
	// In marks the fields as constructor dependencies for go-signal.
	signal.In

	// Logs computes its own cutoff from the configured retention window.
	Logs logs.Repository
	// Traces expires spans by start time.
	Traces traces.Repository
	// Metrics expires individual points by event time.
	Metrics metrics.Repository
	// Events expires events by occurrence time or first receipt when omitted.
	Events events.Repository
	// Queries defines the retention window used to compute the cutoff for traces, metrics and events.
	Queries *query.Config
}

// NewRetention prepares telemetry expiration for the configured event-time window.
// Pass the same value to NewWorker and NewPublisher.
func NewRetention(params RetentionParams) *Retention {
	return &Retention{
		logs: params.Logs, traces: params.Traces, metrics: params.Metrics, events: params.Events, queries: params.Queries,
	}
}

// Retention expires telemetry locally or against a verified snapshot.
type Retention struct {
	logs    logs.Repository
	traces  traces.Repository
	metrics metrics.Repository
	events  events.Repository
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
	_, _ = r.events.Expire(ctx, snapshotPath, cutoff)
}
