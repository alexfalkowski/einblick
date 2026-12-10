package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/query"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLogPage keeps the applied search for the results or a timeout response.
func NewLogPage(search query.Search, services []string, cutoff time.Time, maxRange time.Duration) *LogPage {
	filters := search.Query()
	windows, selectedWindow := search.Time.Presets(maxRange)
	return &LogPage{
		search: search, configuredStart: cutoff, Services: services, maxRange: maxRange,
		Filters: Filters{
			KeepExactBounds: search.KeepExactBounds,
			StartTime:       filters.StartTime,
			EndTime:         filters.EndTime,
			ServiceName:     filters.Service,
			Instance:        filters.Instance,
			Protocol:        filters.Protocol,
			MessageText:     filters.Text,
			Severity:        filters.Severity,
			TraceID:         filters.TraceID,
			SeverityOptions: severityOptions,
			Windows:         windows,
			SelectedWindow:  selectedWindow,
			RecentWindow:    search.Time.SearchWindow,
			PageSize:        filters.PageSize,
		},
	}
}

// LogPage presents the log search controls, matching rows and optional activity chart.
type LogPage struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// Results contains the data from the completed query.
	Results Results
	// Services contains the names available in the service filter.
	Services []string
	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation
	// QueryURL opens the first page with the current filters and time selection.
	QueryURL string

	// ActivityURL counts matching logs over the applied filters and exact interval.
	ActivityURL string
	// Filters contains the active selections as displayed in the form.
	Filters Filters

	configuredStart time.Time
	search          query.Search
	maxRange        time.Duration
}

// ClearResults discards data from the query and keeps the submitted controls.
func (l *LogPage) ClearResults() {
	l.Results = Results{}
	l.setLinks(nil)
}

// RetentionStart returns the query cutoff when available, or the configured cutoff.
func (l *LogPage) RetentionStart() time.Time {
	if l.Results.retentionStart.IsZero() {
		return l.configuredStart
	}
	return l.Results.retentionStart
}

// PartialRange reports whether local retention clipped the log search.
func (l *LogPage) PartialRange() bool {
	return l.RetentionStart().After(l.Filters.StartTime)
}

func (l *LogPage) setLinks(instanceIDs []string) {
	l.Navigation = l.search.Time.Navigation(l.Filters.ServiceName, l.Filters.Protocol, l.Filters.Instance)
	l.QueryURL = l.search.ReloadURL(l.maxRange)
	l.ActivityURL = l.search.ActivityURL()
	l.Instances = l.search.InstancePicker(instanceIDs)
}
