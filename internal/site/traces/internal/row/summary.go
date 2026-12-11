package row

import (
	"path"

	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// BuildSummaries presents the matching spans with links to their retained traces.
func BuildSummaries(summaries []storage.Summary, search filter.Search) []TraceRow {
	rows := make([]TraceRow, len(summaries))
	for i, summary := range summaries {
		rows[i] = TraceRow{Summary: summary, URL: search.TraceURL(summary.TraceID)}
	}
	return rows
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
