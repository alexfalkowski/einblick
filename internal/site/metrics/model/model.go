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
	if f.KeepExactBounds {
		return f.rangeURL(f.StartTime, f.EndTime)
	}
	values := f.queryValues()
	values.Set("window", f.RecentWindow)
	return "/metrics?" + values.Encode()
}

func (f Filters) rangeURL(start, end time.Time) string {
	values := f.queryValues()
	values.Set("start_time", start.Format(time.RFC3339Nano))
	values.Set("end_time", end.Format(time.RFC3339Nano))
	return "/metrics?" + values.Encode()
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

// Group contains charts for a server or database client.
type Group struct {
	// Label identifies the localized heading.
	Label string
	// Protocol identifies an incoming server group, if applicable.
	Protocol string
	// Charts are the group's standard metric panels.
	Charts []Chart
}

// NewResults builds the service picker and navigation before loading data.
func NewResults(filters Filters, configured services.Config) *Results {
	labels := make(map[string]string, len(configured))
	instance := filters.Instance
	for _, service := range configured {
		if !strings.IsEmpty(service.DisplayName) {
			labels[service.ID] = service.DisplayName
		}
		if service.ID == filters.Service && strings.IsEmpty(instance) {
			instance = service.ResourceAttributes["service.instance.id"]
		}
	}
	return &Results{
		Filters: filters, Services: configured.IDs(), ServiceLabels: labels,
		Navigation: filters.Navigation(filters.Service, filters.Protocol, instance),
	}
}

// Results contains the visible service navigation and metric chart groups.
type Results struct {
	// RetentionStart is the cutoff used by the query.
	RetentionStart time.Time
	// Navigation links to signal searches for the displayed interval and service.
	Navigation timerange.Navigation
	// Services lists IDs with a configured dashboard.
	Services []string
	// ServiceLabels supplies optional display names for the service picker.
	ServiceLabels map[string]string
	// Groups contains the server and client metric sections.
	Groups []Group
	// Runtime contains one chart per runtime metric.
	Runtime []Chart
	// Instances lists the runtime series in the order shared by the charts and legend.
	Instances []string
	// Filters contains the exact selection and the browser presets.
	Filters Filters
	// MoreInstances indicates that the runtime chart list was clipped.
	MoreInstances bool
	// HasSamples reports whether any configured metric matched the applied query.
	HasSamples bool
}

// SetMetrics builds standard charts for the configured transports and observed client and runtime data.
func (r *Results) SetMetrics(service *services.Service, readings *storage.ServiceMetrics) {
	r.RetentionStart, r.MoreInstances = readings.RetentionStart, readings.MoreInstances
	r.HasSamples = len(readings.HTTP) > 0 || len(readings.GRPC) > 0 || len(readings.Runtime) > 0
	transports := r.Filters.transports(service)
	if slices.Contains(transports, "http") {
		charts := requestCharts(r.Filters, "http", readings.HTTP)
		r.Groups = append(r.Groups, Group{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := requestCharts(r.Filters, "grpc", readings.GRPC)
		r.Groups = append(r.Groups, Group{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	if charts := clientCharts(r.Filters, readings.SQL, millisecondsPerSecond); len(charts) > 0 {
		r.Groups = append(r.Groups, Group{Label: "metrics.sql", Charts: charts})
		r.HasSamples = true
	}
	if charts := clientCharts(r.Filters, readings.Redis, 1); len(charts) > 0 {
		r.Groups = append(r.Groups, Group{Label: "metrics.redis", Charts: charts})
		r.HasSamples = true
	}
	r.Runtime, r.Instances = runtimeCharts(r.Filters, readings.Runtime)
}
