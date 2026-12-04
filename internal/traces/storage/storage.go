package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage/internal/ingest"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// SpanCounts records the stored, replayed and rejected spans in one export.
type SpanCounts ingest.Counts

// IsEmpty reports whether all span counts are zero.
func (c SpanCounts) IsEmpty() bool {
	return c == SpanCounts{}
}

// Rejected returns the number of rejected spans across all reasons.
func (c SpanCounts) Rejected() int {
	return c.InvalidIDs + c.InvalidTimestamps + c.Conflicting
}

// Repository commits, queries and expires spans in the live database.
type Repository interface {
	// Add commits all accepted spans together before returning their counts.
	Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error)

	// List returns one latest matching span per trace in descending start-time order.
	List(ctx context.Context, search Search) (*TraceSummaries, error)

	// ListWithActivity reads the initial summaries and all matching activity buckets in one snapshot.
	ListWithActivity(ctx context.Context, search Search) (*TraceSummaries, *query.Activity, error)

	// Activity counts all matching traces in timestamp buckets for the search.
	Activity(ctx context.Context, search Search) (*query.Activity, error)

	// Get returns all retained spans in ascending start-time order across services.
	Get(ctx context.Context, traceID string) (*Trace, error)

	// Expire removes spans older than cutoff that are covered by the verified copy.
	// An empty path selects local-only expiration.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}
