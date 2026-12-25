package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/picker"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
)

// NewTracePage keeps the submitted search for the results or a timeout response.
func NewTracePage(search filter.Search, services []string, cutoff time.Time, maxRange time.Duration) *TracePage {
	return &TracePage{
		search: search, Services: services, configuredStart: cutoff, maxRange: maxRange,
	}
}

// TracePage presents trace search matches, a retained trace waterfall, or both for a saved trace link.
type TracePage struct {
	// Filters contains the active selections displayed in the form.
	Filters filter.Controls
	// Instances offers reporting IDs for the applied service and interval.
	Instances picker.Links
	// Operations offers the root span names observed in the applied search scope.
	Operations picker.Links
	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation
	// QueryURL opens the first page or the selected trace lookup.
	QueryURL string
	// LookupURL carries the exact search context for opening a trace by ID.
	LookupURL string
	// ActivityURL requests counts for the displayed search when available.
	ActivityURL string
	// Results contains the data from the completed search and lookup.
	Results Results
	// Services contains the names available in the service filter.
	Services []string

	configuredStart time.Time
	search          filter.Search
	maxRange        time.Duration
}

// ClearResults discards query data and restores the submitted lookup controls.
func (p *TracePage) ClearResults() {
	p.Results = Results{}
	p.PrepareResponse()
}

// PrepareResponse builds controls and links for the displayed search or lookup.
func (p *TracePage) PrepareResponse() {
	search, waterfall := p.Results.Search, p.Results.Waterfall
	var applied filter.Search
	if search != nil && waterfall != nil {
		applied = p.search.WithoutLookup()
	} else {
		applied = p.search
	}

	p.Filters = applied.Controls(p.maxRange)
	p.Navigation = applied.Navigation()
	p.LookupURL = applied.TraceURL(strings.Empty)
	p.ActivityURL = strings.Empty
	if strings.IsEmpty(applied.TraceID) && (search == nil || strings.IsEmpty(search.ErrorLabel)) {
		p.ActivityURL = applied.ActivityURL()
	}
	if search == nil && waterfall != nil {
		p.QueryURL = waterfall.QueryURL
		return
	}

	p.QueryURL = applied.ReloadURL(p.maxRange)
	var ids, operations []string
	if search != nil {
		ids, operations = search.instanceIDs, search.operations
	}
	p.Instances = applied.InstancePicker(ids)
	p.Operations = applied.OperationPicker(operations)
}

// RetentionStart returns the query cutoff when available, or the configured cutoff.
func (p *TracePage) RetentionStart() time.Time {
	if p.Results.Search != nil && strings.IsEmpty(p.Results.Search.ErrorLabel) {
		return p.Results.Search.retentionStart
	}
	if p.Results.Waterfall != nil {
		return p.Results.Waterfall.RetentionStart
	}
	return p.configuredStart
}

// PartialRange reports whether local retention clipped the span search.
func (p *TracePage) PartialRange() bool {
	return strings.IsEmpty(p.Filters.TraceID) && (p.Results.Search == nil || strings.IsEmpty(p.Results.Search.ErrorLabel)) &&
		p.RetentionStart().After(p.Filters.StartTime)
}
