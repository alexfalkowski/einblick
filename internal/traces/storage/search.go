package storage

import (
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	trace "go.opentelemetry.io/proto/otlp/trace/v1"
)

// SearchBounds sets the time range, result limit and continuation for a trace search.
type SearchBounds struct {
	// StartTime is inclusive and selects spans by start time.
	StartTime time.Time
	// EndTime is exclusive and selects spans by start time.
	EndTime time.Time
	// PageToken continues the operation with the same filters and time scope.
	PageToken string
	// PageSize uses the configured maximum when zero.
	PageSize int
}

// SpanSelection identifies which spans can match a trace search.
type SpanSelection string

// AllSpans includes root and child spans.
const AllSpans SpanSelection = strings.Empty

// RootSpans matches spans without a parent ID. Summary searches also return
// the reporting instances and root operations for the browser pickers.
const RootSpans SpanSelection = "root"

// Search selects one summary per trace with a span matching all filters.
type Search struct {
	// Service exactly matches service.name when supplied.
	Service string
	// Instance exactly matches service.instance.id when supplied.
	Instance string `json:"instance,omitempty"`
	// Protocol selects spans from the HTTP or gRPC instrumentation scope.
	Protocol string `json:"protocol,omitempty"`
	// Operation exactly matches the span name when supplied.
	Operation string
	// Status is the canonical OTLP status name, or empty to match every status.
	Status string
	// SpanSelection limits which spans can match. It defaults to AllSpans.
	SpanSelection SpanSelection `json:"span_selection,omitempty"`
	// SearchBounds defines the time scope and pagination.
	SearchBounds
	// MinDurationNS selects spans lasting at least this many nanoseconds.
	MinDurationNS uint64
}

// Prepare normalizes the time bounds, applies the default page size, and
// validates the search before admission.
func (s *Search) Prepare(cfg *query.Config) error {
	if !query.IsProtocolValid(s.Protocol) {
		return query.ErrInvalidQuery
	}
	if !strings.IsEmpty(s.Status) {
		if _, known := trace.Status_StatusCode_value[s.Status]; !known {
			return query.ErrInvalidQuery
		}
	}
	s.StartTime, s.EndTime = s.StartTime.UTC(), s.EndTime.UTC()
	if err := cfg.ValidateRange(s.StartTime, s.EndTime); err != nil {
		return err
	}
	if s.PageSize == 0 {
		s.PageSize = cfg.MaxResults
	}
	if s.PageSize < 1 || s.PageSize > cfg.MaxResults {
		return query.ErrInvalidQuery
	}
	return nil
}

// Summary describes the latest matching span of one trace.
type Summary struct {
	// StartTime is the matching span's exact start.
	StartTime time.Time
	// TraceID identifies the distributed trace in hexadecimal.
	TraceID string
	// Service is the matching span's service.name.
	Service string
	// Operation is the matching span's name.
	Operation string
	// Scope is the matching span's instrumentation scope name.
	Scope string
	// DurationNS is the matching span's exact duration in nanoseconds.
	DurationNS uint64
	// Status is the matching span's OTLP status code.
	Status trace.Status_StatusCode
}

// TraceSummaries contains the latest matching span from each selected trace.
type TraceSummaries struct {
	// InstanceIDs lists reporting IDs for the service and interval on RootSpans searches, most recent first.
	InstanceIDs []string
	// Operations lists distinct names for the service, instance, protocol and interval on RootSpans searches.
	Operations []string
	// RetentionStart is the inclusive retention cutoff used for this search.
	RetentionStart time.Time
	// NextPageToken continues this query; empty means no further rows.
	NextPageToken string
	// Rows contains the matching results in their query order.
	Rows []Summary
}
