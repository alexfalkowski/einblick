package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewResults builds the service and instance pickers and cross-signal navigation.
func NewResults(filters Filters, configured services.Config, ids []string) *Results {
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
		Instances:  instances.New(ids, "/metrics", filters.queryValues(), filters.Selection),
	}
}

// Results contains the visible service navigation and metric chart groups.
type Results struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// RetentionStart is the cutoff used by the query.
	RetentionStart time.Time
	// Navigation links to signal searches for the displayed interval and service.
	Navigation timerange.Navigation
	// Services lists IDs with a configured dashboard.
	Services []string
	// ServiceLabels supplies optional display names for the service picker.
	ServiceLabels map[string]string
	// Inbound contains the selected server panels.
	Inbound []Panel
	// Outbound contains client panels with observations in the selected range.
	Outbound []Panel
	// System contains Go runtime and any observed filesystem charts.
	System []SeriesPanel
	// Filters contains the exact selection and the browser presets.
	Filters Filters
	// HasSamples reports whether any configured metric matched the applied query.
	HasSamples bool
}

// SetMetrics builds charts for the configured transports, observed clients and system measurements.
func (r *Results) SetMetrics(service *services.Service, readings *storage.ServiceMetrics) {
	r.RetentionStart = readings.RetentionStart
	filters := r.Filters
	if filters.StartTime.Before(r.RetentionStart) {
		filters.StartTime = r.RetentionStart
	}
	r.setOutbound(filters, readings)
	r.HasSamples = len(readings.HTTP) > 0 || len(readings.GRPC) > 0 || len(readings.Runtime) > 0 ||
		len(r.Outbound) > 0 || len(readings.Filesystems) > 0
	if !r.HasSamples {
		return
	}

	transports := filters.transports(service)
	if slices.Contains(transports, "http") {
		charts := serverRequestCharts(filters, "http", readings.HTTP)
		r.Inbound = append(r.Inbound, Panel{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := serverRequestCharts(filters, "grpc", readings.GRPC)
		r.Inbound = append(r.Inbound, Panel{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	r.System = append(r.System, runtimePanel(filters, readings.Runtime))
	if len(readings.Filesystems) > 0 {
		r.System = append(r.System, filesystemPanel(filters, readings.Filesystems))
	}
}

func (r *Results) setOutbound(filters Filters, readings *storage.ServiceMetrics) {
	if len(readings.HTTPClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.requests_per_second", readings.HTTPClient)
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.calls_per_second", readings.GRPCClient)
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.grpc_client", Charts: charts})
	}
	if charts := databaseClientCharts(filters, readings.SQL, millisecondsPerSecond); len(charts) > 0 {
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.sql", Charts: charts})
	}
	if charts := databaseClientCharts(filters, readings.Redis, 1); len(charts) > 0 {
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.redis", Charts: charts})
	}
}

// Panel contains charts for one server or client protocol.
type Panel struct {
	// Label identifies the localized heading.
	Label string
	// Protocol identifies an incoming server group, if applicable.
	Protocol string
	// Charts are the group's standard metric panels.
	Charts []Chart
}

// SeriesPanel presents charts with a shared legend.
type SeriesPanel struct {
	// Label identifies the localized heading.
	Label string
	// Charts are ordered as they appear in the panel.
	Charts []Chart
	// Series lists legend entries in the order shared by all charts.
	Series []string
}
