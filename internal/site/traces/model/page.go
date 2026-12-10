package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewTracePage prepares the search or lookup controls for the submitted filters.
func NewTracePage(filters Filters, services []string, cutoff time.Time, maxRange time.Duration) *TracePage {
	return &TracePage{
		filters: filters, Services: services, configuredStart: cutoff, maxRange: maxRange,
	}
}

// TracePage presents trace search matches, a retained trace waterfall, or both for a saved trace link.
type TracePage struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation
	// QueryURL opens the first page or the selected trace lookup.
	QueryURL string
	// Results contains the data from the completed search and lookup.
	Results Results
	// Services contains the names available in the service filter.
	Services []string

	configuredStart time.Time
	filters         Filters
	maxRange        time.Duration
}

// ClearResults discards query data and restores the submitted lookup controls.
func (p *TracePage) ClearResults() {
	p.Results = Results{}
	p.SetLinks()
}

// Filters returns the controls for the search behind a completed lookup or the submitted filters.
func (p *TracePage) Filters() Filters {
	filters := p.filters
	if p.Results.Search != nil && p.Results.Waterfall != nil {
		filters.TraceID, filters.PageToken = strings.Empty, strings.Empty
	}
	return filters
}

// SetLinks prepares navigation and reporting-instance links for the displayed search or lookup.
func (p *TracePage) SetLinks() {
	filters := p.Filters()
	p.Navigation = filters.navigation()
	search := p.Results.Search
	if search == nil && p.Results.Waterfall != nil {
		p.QueryURL = p.Results.Waterfall.QueryURL
		return
	}
	p.QueryURL = filters.ReloadURL(p.maxRange)
	var ids []string
	if search != nil {
		ids = search.instanceIDs
	}
	p.Instances = instances.New(ids, "/traces", filters.values(), filters.selection())
}

// RetentionStart returns the query cutoff when available, or the configured cutoff.
func (p *TracePage) RetentionStart() time.Time {
	if p.Results.Search != nil && p.Results.Search.ErrorLabel == "" {
		return p.Results.Search.retentionStart
	}
	if p.Results.Waterfall != nil {
		return p.Results.Waterfall.retentionStart
	}
	return p.configuredStart
}

// PartialRange reports whether local retention clipped the span search.
func (p *TracePage) PartialRange() bool {
	return strings.IsEmpty(p.Filters().TraceID) && (p.Results.Search == nil || strings.IsEmpty(p.Results.Search.ErrorLabel)) &&
		p.RetentionStart().After(p.filters.StartTime)
}
