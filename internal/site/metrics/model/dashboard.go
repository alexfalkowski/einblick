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

// NewDashboard builds the service and instance pickers and cross-signal navigation.
func NewDashboard(filters Filters, configured services.Config, ids []string) *Dashboard {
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
	return &Dashboard{
		Filters: filters, Services: configured.IDs(), ServiceLabels: labels,
		Navigation: filters.Navigation(filters.Service, filters.Protocol, instance),
		Instances:  instances.New(ids, "/metrics", filters.queryValues(), filters.Selection),
	}
}

// Dashboard groups the selected service's metric charts, filters and navigation.
type Dashboard struct {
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
	System []Panel
	// Filters contains the exact selection and the browser presets.
	Filters Filters
	// HasSamples reports whether any configured metric matched the applied query.
	HasSamples bool
	// TimedOut keeps the configured charts visible with empty plots after a query deadline.
	TimedOut bool
}

// PartialRange reports whether local retention clipped the selected service's dashboard.
func (d *Dashboard) PartialRange() bool {
	return slices.Contains(d.Services, d.Filters.Service) && d.RetentionStart.After(d.Filters.StartTime)
}

// SetMetrics builds charts for the configured transports, observed clients and system measurements.
func (d *Dashboard) SetMetrics(service *services.Service, readings *storage.ServiceMetrics) {
	d.RetentionStart = readings.RetentionStart
	filters := d.Filters
	if filters.StartTime.Before(d.RetentionStart) {
		filters.StartTime = d.RetentionStart
	}
	d.setOutbound(filters, readings)
	d.HasSamples = len(readings.HTTP) > 0 || len(readings.GRPC) > 0 || len(readings.Runtime) > 0 ||
		len(d.Outbound) > 0 || len(readings.Filesystems) > 0
	if !d.HasSamples {
		return
	}

	d.setStandardPanels(filters, service, readings)
	if len(readings.Filesystems) > 0 {
		d.System = append(d.System, filesystemPanel(filters, readings.Filesystems))
	}
}

// SetTimeout shows the selected service's standard charts with just their headings and time axes.
func (d *Dashboard) SetTimeout(service *services.Service, cutoff time.Time) {
	d.TimedOut = true
	d.RetentionStart = cutoff
	if service != nil {
		d.setStandardPanels(d.Filters, service, nil)
	}
}

func (d *Dashboard) setStandardPanels(filters Filters, service *services.Service, readings *storage.ServiceMetrics) {
	transports := filters.transports(service)
	if slices.Contains(transports, "http") {
		charts := serverRequestCharts(filters, "http", readings)
		d.Inbound = append(d.Inbound, Panel{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := serverRequestCharts(filters, "grpc", readings)
		d.Inbound = append(d.Inbound, Panel{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	d.System = append(d.System, runtimePanel(filters, readings))
}

func (d *Dashboard) setOutbound(filters Filters, readings *storage.ServiceMetrics) {
	if len(readings.HTTPClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.requests_per_second", readings.HTTPClient)
		d.Outbound = append(d.Outbound, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.calls_per_second", readings.GRPCClient)
		d.Outbound = append(d.Outbound, Panel{Label: "metrics.grpc_client", Charts: charts})
	}
	if len(readings.SQL.Operations) > 0 || len(readings.SQL.Connections) > 0 {
		d.Outbound = append(d.Outbound, databaseClientPanel(filters, "metrics.sql", readings.SQL, millisecondsPerSecond))
	}
	if len(readings.Redis.Operations) > 0 || len(readings.Redis.Connections) > 0 {
		d.Outbound = append(d.Outbound, databaseClientPanel(filters, "metrics.redis", readings.Redis, 1))
	}
}

// Panel contains the main and optional diagnostic charts for one group.
type Panel struct {
	// Label identifies the localized heading.
	Label string
	// Protocol identifies an incoming server group, if applicable.
	Protocol string
	// DetailsLabel identifies the localized disclosure label.
	DetailsLabel string
	// Charts are visible by default.
	Charts []Chart
	// Details are available through a disclosure.
	Details []Chart
	// Series lists shared legend entries in chart series order.
	Series []string
}
