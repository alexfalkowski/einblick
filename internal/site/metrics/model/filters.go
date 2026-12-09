package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Filters contains the applied service and the shared time controls.
type Filters struct {
	// Selection holds the exact time bounds and selected preset.
	timerange.Selection
	// Service is the catalog entry selected by its exact ID.
	Service string
	// Protocol limits the incoming server panels when supplied.
	Protocol string
	// Instance filters by exact service.instance.id when supplied.
	Instance string
	// RecentWindow is the preset applied by the search button outside Custom mode.
	RecentWindow string
	// SelectedWindow identifies the highlighted preset.
	SelectedWindow string
	// Windows contains the available presets for the configured range limit.
	Windows []timerange.Preset
	// KeepExactBounds preserves the applied start and end on reload.
	KeepExactBounds bool
}

// NewFilters presents the selected query in the browser time controls.
func NewFilters(selection timerange.Selection, keepExactBounds bool, maxRange time.Duration, service, protocol, instance string) Filters {
	windows, selected := selection.Presets(maxRange)
	var recent string
	if !keepExactBounds {
		recent = selection.ReloadWindow(maxRange)
	}

	return Filters{
		Selection: selection, Service: service, Protocol: protocol, Instance: instance,
		Windows: windows, SelectedWindow: selected, RecentWindow: recent, KeepExactBounds: keepExactBounds,
	}
}

// Query builds the native profile selection from the chosen catalog entry.
func (f Filters) Query(service *services.Service) storage.ServiceQuery {
	return storage.ServiceQuery{
		Service: service.ID, Instance: f.Instance, Transports: f.transports(service), ResourceAttributes: service.ResourceAttributes,
		StartTime: f.StartTime, EndTime: f.EndTime,
	}
}

func (f Filters) transports(service *services.Service) []string {
	if strings.IsEmpty(f.Protocol) {
		return service.Transports
	}
	if slices.Contains(service.Transports, f.Protocol) {
		return []string{f.Protocol}
	}
	return nil
}

// ReloadURL keeps rolling selections fresh and Custom ranges fixed.
func (f Filters) ReloadURL() string {
	values := f.queryValues()
	if f.KeepExactBounds {
		f.SetBounds(values)
	} else {
		values.Set("window", f.RecentWindow)
	}
	return "/metrics?" + values.Encode()
}

// FullPageURL requests charts for the applied selection, including its exact bounds.
func (f Filters) FullPageURL() string {
	values := f.queryValues()
	f.SetBounds(values)
	values.Set("charts", "full")
	return "/metrics?" + values.Encode()
}

func (f Filters) bucketURL(start, end time.Time) string {
	f.Selection = timerange.Selection{StartTime: start, EndTime: end}
	return f.FullPageURL()
}

func (f Filters) queryValues() url.Values {
	values := url.Values{"service": {f.Service}}
	if !strings.IsEmpty(f.Instance) {
		values.Set("instance", f.Instance)
	}
	if !strings.IsEmpty(f.Protocol) {
		values.Set("protocol", f.Protocol)
	}
	return values
}
