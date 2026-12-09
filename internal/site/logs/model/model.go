package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/time"
)

// LogPage presents the log search controls, matching rows and optional activity chart.
type LogPage struct {
	// Logs contains the rows and controls for the applied search.
	*Logs

	// Activity contains the chart. It is absent for page entry and pagination.
	Activity *activity.Activity
	// Services contains the names available in the service filter.
	Services []string
	// ActivityTimeoutMS bounds the browser's standalone activity request in milliseconds.
	ActivityTimeoutMS int64
}

// Logs contains the filters and results for the full and partial views.
type Logs struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation

	// NextURL continues the current search. It is empty on the last page.
	NextURL string

	// QueryURL opens the first page with the current filters and time selection.
	QueryURL string

	// ActivityURL counts matching logs over the applied filters and exact interval.
	ActivityURL string

	// RetentionStart is the oldest selectable local time at the last search.
	RetentionStart time.Time

	// Rows contains matching logs in newest-first order.
	Rows []LogRow

	// Filters contains the active selections as displayed in the form.
	Filters Filters
}

// PartialRange reports whether local retention clipped the log search.
func (l *Logs) PartialRange() bool {
	return l.RetentionStart.After(l.Filters.StartTime)
}

// Filters holds the display values for the log search form.
type Filters struct {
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
	SeverityOptions []FilterOption

	// Windows holds the recent ranges that fit the configured search limit.
	Windows []timerange.Preset

	// PageSize is the requested number of results. Zero uses the configured size.
	PageSize int

	// KeepExactBounds opens the date picker for the applied fixed interval.
	KeepExactBounds bool
}

// FilterOption pairs a form value with its localized label.
type FilterOption struct {
	// Value is the browser form value.
	Value string

	// Label identifies the catalog text for the choice.
	Label string
}

// LogRow contains the table values and expandable details for a result.
type LogRow struct {
	// EventTime is the event timestamp in UTC, with its original precision.
	EventTime time.Time

	// ServiceName identifies the service that produced the log, when known.
	ServiceName string

	// Severity is the normalized level used for the table label and color.
	Severity string

	// ReportedSeverity preserves the level label supplied by the producing service.
	ReportedSeverity string

	// Message preserves the text of a nonblank string message.
	Message string

	// MessageLabel identifies the localized summary for an empty or structured message.
	MessageLabel string

	// TraceID is the hexadecimal trace identifier, when present.
	TraceID string

	// TraceURL opens the distributed trace in the applied range when a valid ID is present.
	TraceURL string

	// RelatedLogsURL opens the current search with the row's trace as a filter.
	RelatedLogsURL string

	// Match holds a preview of the first literal message match, when present.
	Match *MessageMatch

	// Details contains the fields shown when the row is expanded.
	Details LogDetails
}

// MessageMatch provides the parts of a message preview around the search text.
type MessageMatch struct {
	// Before is the visible context before the match.
	Before string

	// Text is the matching text as it appears in the original message.
	Text string

	// After is the visible context after the match.
	After string
}
