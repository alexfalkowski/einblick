package filter

import (
	"github.com/alexfalkowski/einblick/v3/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Controls holds the display values for the trace search form.
type Controls struct {
	// LogControls carries fields from the originating Logs search for a trace lookup.
	LogControls map[string]string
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
	// Controls provide the applied time range and available presets for the Traces form.
	timerange.Controls
	// PageSize is the requested result count. Zero uses the configured size.
	PageSize int
}

// Controls presents the applied selection and allowed presets.
func (s Search) Controls(maxRange time.Duration) Controls {
	return Controls{
		Controls: s.selection.Controls(s.keepExactBounds, maxRange),
		Service:  s.filters.Service, Instance: s.filters.Instance, Protocol: s.filters.Protocol,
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
