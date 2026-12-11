package filter

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Controls holds the display values for the trace search form.
type Controls struct {
	// StartTime is the inclusive UTC bound for matching spans.
	StartTime time.Time
	// EndTime is the exclusive UTC bound for matching spans.
	EndTime time.Time
	// Service is the selected service. Empty selects all services.
	Service string
	// Instance is the selected service instance. Empty selects all instances.
	Instance string
	// Protocol is the selected instrumentation protocol.
	Protocol string
	// Operation is the exact span name to match.
	Operation string
	// Status is the OTLP span status to match. Empty selects all statuses.
	Status string
	// TraceID selects a lookup across services when present.
	TraceID string
	// MinDurationInput keeps the submitted Go duration expression.
	MinDurationInput string
	// SelectedWindow is the highlighted preset, or empty for exact dates.
	SelectedWindow string
	// RecentWindow carries a rolling preset through pagination.
	RecentWindow string
	// LogControls carries fields from the originating Logs search for a trace lookup.
	LogControls map[string]string
	// Windows holds the rolling presets allowed by the configured search limit.
	Windows []timerange.Preset
	// PageSize is the requested result count. Zero uses the configured size.
	PageSize int
	// KeepExactBounds preserves the applied dates on reload.
	KeepExactBounds bool
}

// Controls presents the applied selection and allowed presets.
func (s Search) Controls(maxRange time.Duration) Controls {
	windows, selected := s.selection.Presets(maxRange)
	return Controls{
		StartTime: s.selection.StartTime, EndTime: s.selection.EndTime, KeepExactBounds: s.keepExactBounds,
		Windows: windows, SelectedWindow: selected, RecentWindow: s.selection.SearchWindow,
		Service: s.filters.Service, Instance: s.filters.Instance, Protocol: s.filters.Protocol,
		Operation: s.filters.Operation, Status: s.filters.Status, TraceID: s.TraceID,
		MinDurationInput: s.minDurationInput, PageSize: s.filters.PageSize, LogControls: s.logControls(),
	}
}

func (s Search) logControls() map[string]string {
	if strings.IsEmpty(s.TraceID) || s.logFilters == nil {
		return nil
	}

	values := map[string]string{"from": "logs"}
	for _, field := range []string{"severity", "text"} {
		if s.logFilters.Has(field) {
			values[field] = s.logFilters.Get(field)
		}
	}
	return values
}
