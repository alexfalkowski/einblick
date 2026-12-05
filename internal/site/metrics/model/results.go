package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Panel contains charts for one server or client protocol.
type Panel struct {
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
	// Inbound contains the selected server panels.
	Inbound []Panel
	// Outbound contains client panels with observations in the selected range.
	Outbound []Panel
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
	transports := r.Filters.transports(service)
	if slices.Contains(transports, "http") {
		charts := serverRequestCharts(r.Filters, "http", readings.HTTP)
		r.Inbound = append(r.Inbound, Panel{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := serverRequestCharts(r.Filters, "grpc", readings.GRPC)
		r.Inbound = append(r.Inbound, Panel{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	if len(readings.HTTPClient) > 0 {
		charts := outboundRequestCharts(r.Filters, "metrics.requests_per_second", readings.HTTPClient)
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(r.Filters, "metrics.calls_per_second", readings.GRPCClient)
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.grpc_client", Charts: charts})
	}
	if charts := databaseClientCharts(r.Filters, readings.SQL, millisecondsPerSecond); len(charts) > 0 {
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.sql", Charts: charts})
	}
	if charts := databaseClientCharts(r.Filters, readings.Redis, 1); len(charts) > 0 {
		r.Outbound = append(r.Outbound, Panel{Label: "metrics.redis", Charts: charts})
	}
	r.HasSamples = len(readings.HTTP) > 0 || len(readings.GRPC) > 0 || len(readings.Runtime) > 0 || len(r.Outbound) > 0
	r.Runtime, r.Instances = runtimeCharts(r.Filters, readings.Runtime)
}
