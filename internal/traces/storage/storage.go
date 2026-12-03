package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/time"
	v1 "go.opentelemetry.io/proto/otlp/collector/trace/v1"
)

// headerRow holds resource or scope metadata. Its row ID is zero until inserted.
type headerRow struct {
	// message contains the incoming resource or scope and its schema URL.
	message proto.Message
	// normalized contains the fields representable in stored ProtoJSON.
	normalized proto.Message
	// storedMatches records matches (true) and conflicts (false) by retained header row ID.
	storedMatches map[int64]bool
	// requestMatches records matches (true) and conflicts (false) by original header pointer in this export.
	requestMatches map[*headerRow]bool
	// rowID identifies the stored header.
	rowID int64
}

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

// Repository commits, queries and expires spans in the live database.
type Repository interface {
	// Add commits all accepted spans together before returning their counts.
	Add(ctx context.Context, req *v1.ExportTraceServiceRequest) (SpanCounts, error)

	// List returns one latest matching span per trace in descending start-time order.
	List(ctx context.Context, search Search) (*Page, error)

	// ListWithActivity reads the first summary page and all matching buckets in one snapshot.
	ListWithActivity(ctx context.Context, search Search) (*Page, *query.Activity, error)

	// Activity counts all matching traces in timestamp buckets for the search.
	Activity(ctx context.Context, search Search) (*query.Activity, error)

	// Get returns all retained spans in ascending start-time order across services.
	Get(ctx context.Context, traceID string) (*Trace, error)

	// Expire removes spans older than cutoff that are covered by the verified copy.
	// An empty path selects local-only expiration.
	Expire(ctx context.Context, path string, cutoff time.Time) (int64, error)
}
