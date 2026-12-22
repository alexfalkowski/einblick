package filter

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/net/url"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Selection contains the applied service and the shared time controls.
type Selection struct {
	// Service is the catalog entry selected by its exact ID.
	Service string
	// Protocol limits the incoming server panels when supplied.
	Protocol string
	// Instance filters by exact service.instance.id when supplied.
	Instance string
	// Controls carries the applied time range and the presets available in the time picker.
	timerange.Controls
	// MetricsInterval sets the same minimum bucket width for populated and empty charts.
	MetricsInterval time.Duration
}

// New presents the selected query in the browser time controls.
func New(selection timerange.Selection, keepExactBounds bool, maxRange time.Duration, service, protocol, instance string) Selection {
	controls := selection.Controls(keepExactBounds, maxRange)
	if keepExactBounds {
		controls.RecentWindow = strings.Empty
	} else {
		controls.RecentWindow = selection.ReloadWindow(maxRange)
	}

	return Selection{
		Controls: controls, Service: service, Protocol: protocol, Instance: instance,
	}
}

// Query builds the native profile selection from the chosen catalog entry.
func (f Selection) Query(service *services.Service) storage.ServiceQuery {
	return storage.ServiceQuery{
		Service: service.ID, Instance: f.Instance, Transports: f.Transports(service),
		StartTime: f.StartTime, EndTime: f.EndTime, MetricsInterval: f.MetricsInterval,
	}
}

// Transports selects catalog transports that match the applied protocol.
func (f Selection) Transports(service *services.Service) []string {
	if strings.IsEmpty(f.Protocol) {
		return service.Transports
	}
	if slices.Contains(service.Transports, f.Protocol) {
		return []string{f.Protocol}
	}
	return nil
}

// ReloadURL keeps rolling selections fresh and Custom ranges fixed.
func (f Selection) ReloadURL() string {
	values := f.Values()
	if f.KeepExactBounds {
		f.SetBounds(values)
	} else {
		values.Set("window", f.RecentWindow)
	}
	return strings.Concat("/metrics?", values.Encode())
}

// BucketURL links to a fixed interval within the current selection.
func (f Selection) BucketURL(start, end time.Time) string {
	values := f.Values()
	selection := timerange.Selection{StartTime: start, EndTime: end}
	selection.SetExactBounds(values)
	return strings.Concat("/metrics?", values.Encode())
}

// Values returns the service, instance and protocol for a Metrics link.
func (f Selection) Values() url.Values {
	values := url.Values{"service": {f.Service}}
	if !strings.IsEmpty(f.Instance) {
		values.Set("instance", f.Instance)
	}
	if !strings.IsEmpty(f.Protocol) {
		values.Set("protocol", f.Protocol)
	}
	return values
}
