package model

import (
	"path"

	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewSearchPage builds the trace links and navigation for a search page.
func NewSearchPage(filters Filters, summaries *storage.TraceSummaries, maxRange time.Duration) *TracePage {
	page := &TracePage{
		Navigation: filters.navigation(),
		Instances:  instances.New(summaries.InstanceIDs, "/traces", filters.values(), filters.selection()),
		Filters:    filters, QueryURL: filters.ReloadURL(maxRange),
		NextURL: filters.NextURL(summaries.NextPageToken), RetentionStart: summaries.RetentionStart,
	}
	page.Traces = make([]TraceRow, len(summaries.Rows))
	for i, row := range summaries.Rows {
		page.Traces[i] = TraceRow{Summary: row, URL: filters.TraceURL(row.TraceID)}
	}
	return page
}

// TracePage presents trace search matches, a retained trace waterfall, or both for a saved trace link.
type TracePage struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// OpenTrace is the lookup opened over the search results by a full-page trace link.
	OpenTrace *TracePage

	// Activity counts one matching root span per trace over the search range.
	Activity *activity.Activity
	// Services contains the names available in the service filter.
	Services []string

	// TimelineTicks labels the start, midpoint and end in a shared time unit.
	TimelineTicks [3]string

	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation

	// RetentionStart is the earliest retained start at query time.
	RetentionStart time.Time
	// SearchErrorLabel identifies the localized message when a saved trace opens over an unavailable search.
	SearchErrorLabel string
	// QueryURL is the first-page reload URL.
	QueryURL string
	// NextURL is empty at exhaustion.
	NextURL string
	// BackURL returns from lookup to the originating trace search.
	BackURL string
	// RelatedLogsURL searches logs for the same trace within the same dates.
	RelatedLogsURL string
	// Traces contains the latest matching root span per trace in search order.
	Traces []TraceRow
	// Resources holds the shared source details referenced by waterfall rows.
	Resources []*TraceResource
	// Scopes holds the instrumentation fields referenced by waterfall rows.
	Scopes []*TraceScope
	// Spans contains all retained spans in chronological order.
	Spans []SpanRow
	// Filters are the applied filter values and time controls.
	Filters Filters
	// ActivityTimeoutMS bounds the browser's standalone activity request in milliseconds.
	ActivityTimeoutMS int64
}

// PartialRange reports whether local retention clipped the span search.
func (p *TracePage) PartialRange() bool {
	return strings.IsEmpty(p.Filters.TraceID) && strings.IsEmpty(p.SearchErrorLabel) && p.RetentionStart.After(p.Filters.StartTime)
}

// TraceRow adds a browser detail link to the matching span summary.
type TraceRow struct {
	// URL opens the retained trace over the current search.
	URL string
	// Summary describes the latest matching root span.
	storage.Summary
}

// ScopeLabel shows the package name for a path-like instrumentation scope.
func (r TraceRow) ScopeLabel() string {
	if strings.IsEmpty(r.Scope) {
		return strings.Empty
	}
	return path.Base(r.Scope)
}

// Duration formats the matching span's duration for the results table.
func (r TraceRow) Duration() string {
	return formatSpanDuration(r.DurationNS)
}

// StatusLabel returns the catalog key for the matching span status.
func (r TraceRow) StatusLabel() string {
	return statusLabel(r.Status)
}
