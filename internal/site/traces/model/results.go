package model

import (
	"path"

	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Results holds the search and lookup associated with a trace page.
type Results struct {
	// Search contains the matches or an error for the background search.
	Search *SearchResults
	// Waterfall contains the selected trace, including lookups with no retained spans.
	Waterfall *Waterfall
}

// SearchResults contains a completed trace search or its unavailable range.
type SearchResults struct {
	// ErrorLabel identifies the message when a saved trace opens over an unavailable search.
	ErrorLabel string
	// Activity counts one matching root span per trace over the search range.
	Activity *activity.Activity
	// NextURL is empty at exhaustion.
	NextURL string
	// Traces contains the latest matching root span per trace in search order.
	Traces []TraceRow

	retentionStart time.Time
	instanceIDs    []string
}

// SetSearch attaches the rows and activity for the page's background search.
func (p *TracePage) SetSearch(filters Filters, summaries *storage.TraceSummaries, buckets *query.Activity) {
	rows := make([]TraceRow, len(summaries.Rows))
	for i, row := range summaries.Rows {
		rows[i] = TraceRow{Summary: row, URL: filters.TraceURL(row.TraceID)}
	}
	p.Results.Search = &SearchResults{
		Traces: rows, NextURL: filters.NextURL(summaries.NextPageToken), Activity: activity.New(buckets, filters.BucketURL),
		retentionStart: summaries.RetentionStart, instanceIDs: summaries.InstanceIDs,
	}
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
