package filter

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Controls presents the applied search in the form.
func (s Search) Controls(maxRange time.Duration) Controls {
	windows, selectedWindow := s.Time.Presets(maxRange)
	return Controls{
		KeepExactBounds: s.KeepExactBounds,
		StartTime:       s.Time.StartTime,
		EndTime:         s.Time.EndTime,
		ServiceName:     s.filters.Service,
		Instance:        s.filters.Instance,
		Protocol:        s.filters.Protocol,
		MessageText:     s.filters.Text,
		Severity:        s.filters.Severity,
		TraceID:         s.filters.TraceID,
		SeverityOptions: severityOptions,
		Windows:         windows,
		SelectedWindow:  selectedWindow,
		RecentWindow:    s.Time.SearchWindow,
		PageSize:        s.filters.PageSize,
	}
}

// Controls holds the display values for the log search form.
type Controls struct {
	// StartTime is the inclusive UTC bound submitted with filters and pagination.
	StartTime time.Time

	// EndTime is the exclusive UTC bound submitted with filters and pagination.
	EndTime time.Time

	// ServiceName is the exact selected service. Empty selects all services.
	ServiceName string

	// Instance is the exact selected service instance. Empty selects all instances.
	Instance string

	// Protocol is the selected request system. Empty selects all protocols.
	Protocol string

	// MessageText is the literal text to find within string log messages.
	MessageText string

	// Severity is the selected level. Empty selects all levels.
	Severity string

	// TraceID is the hexadecimal identifier selected for correlation.
	TraceID string

	// SelectedWindow is the selected relative preset shown in the time picker.
	SelectedWindow string

	// RecentWindow is the preset for the next search. An empty value keeps the absolute bounds.
	RecentWindow string

	// SeverityOptions lists the available levels in ascending severity order.
	SeverityOptions []SeverityOption

	// Windows holds the recent ranges that fit the configured search limit.
	Windows []timerange.Preset

	// PageSize is the requested number of results. Zero uses the configured size.
	PageSize int

	// KeepExactBounds opens the date picker for the applied fixed interval.
	KeepExactBounds bool
}

// SeverityOption pairs a level's form value with its localized label.
type SeverityOption struct {
	// Value is the browser form value.
	Value string

	// Label identifies the catalog text for the choice.
	Label string
}

var severityOptions = []SeverityOption{
	{Value: "DEBUG", Label: "logs.level.debug"},
	{Value: "INFO", Label: "logs.level.info"},
	{Value: "WARN", Label: "logs.level.warn"},
	{Value: "ERROR", Label: "logs.level.error"},
	{Value: "FATAL", Label: "logs.level.fatal"},
}
