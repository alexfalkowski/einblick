package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// SpanCounts records the stored, replayed and rejected spans in one export.
type SpanCounts struct {
	// Stored counts newly committed spans.
	Stored int
	// Replayed counts identical spans already present in storage.
	Replayed int
	// InvalidIDs counts spans with invalid trace or span IDs.
	InvalidIDs int
	// InvalidTimestamps counts spans with missing or reversed timestamps.
	InvalidTimestamps int
	// Conflicting counts spans that differ from the retained span with the same IDs.
	Conflicting int
}

// IsEmpty reports whether all span counts are zero.
func (c SpanCounts) IsEmpty() bool {
	return c == SpanCounts{}
}

// Rejected returns the number of rejected spans across all reasons.
func (c SpanCounts) Rejected() int {
	return c.InvalidIDs + c.InvalidTimestamps + c.Conflicting
}

// Repository commits and queries retained spans.
type Repository interface {
	// Add commits all accepted spans together before returning their counts.
	Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error)

	// List returns one latest matching span per trace in descending start-time order.
	List(ctx context.Context, search Search) (*TraceSummaries, error)

	// ListWithActivity reads the requested summaries and activity for the entire search in one snapshot.
	ListWithActivity(ctx context.Context, search Search) (*TraceSummaries, *query.Activity, error)

	// Activity counts all matching traces in timestamp buckets for the search.
	Activity(ctx context.Context, search Search) (*query.Activity, error)

	// Get returns all retained spans in ascending start-time order across services.
	Get(ctx context.Context, traceID string) (*Trace, error)
}
