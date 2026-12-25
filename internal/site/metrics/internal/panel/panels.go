package panel

import (
	events "github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/go-service/v4/slices"
)

// Build assembles the chart groups for a service. Nil readings request the
// configured empty plots for a timeout. A completed query with no readings
// returns nil so the page can show its empty state.
func Build(filters filter.Selection, service *services.Service, readings *storage.ServiceMetrics) *Panels {
	if service == nil || (readings != nil && !readings.HasReadings()) {
		return nil
	}

	if readings != nil && filters.StartTime.Before(readings.RetentionStart) {
		filters.StartTime = readings.RetentionStart
	}

	panels := &Panels{
		Inbound: inboundPanels(filters, service, readings),
		System:  systemPanels(filters, readings),
	}
	if readings != nil {
		panels.Outbound = outboundPanels(filters, readings)
		if len(readings.Deployments) > 0 {
			panels.setDeployments(readings.Deployments)
		}
	}
	return panels
}

// Panels groups a service's charts by the work they measure.
type Panels struct {
	// Inbound contains the selected server panels.
	Inbound []Panel
	// Outbound contains client panels with observations in the selected range.
	Outbound []Panel
	// System contains Go runtime and any observed filesystem or host charts.
	System []Panel
	// Deployments shares positions and details across charts with the same retained time axis.
	Deployments []Deployment
}

func (p *Panels) setDeployments(events []events.Metadata) {
	for _, panels := range [][]Panel{p.Inbound, p.Outbound, p.System} {
		for _, panel := range panels {
			for i := range panel.Charts {
				chart := &panel.Charts[i]
				if p.Deployments == nil {
					p.Deployments = chart.deployments(events)
				}
				chart.Deployments = p.Deployments
			}
		}
	}
}

// Panel contains the charts for one group.
type Panel struct {
	// Label identifies the localized heading.
	Label string
	// Protocol identifies an incoming server group, if applicable.
	Protocol string
	// Charts follow the panel's display order.
	Charts []Chart
	// Series lists shared legend entries in chart series order.
	Series []string
}

func inboundPanels(filters filter.Selection, service *services.Service, readings *storage.ServiceMetrics) []Panel {
	var panels []Panel
	transports := filters.Transports(service)
	if slices.Contains(transports, "http") {
		charts := serverRequestCharts(filters, "http", readings)
		panels = append(panels, Panel{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := serverRequestCharts(filters, "grpc", readings)
		panels = append(panels, Panel{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	return panels
}

func outboundPanels(filters filter.Selection, readings *storage.ServiceMetrics) []Panel {
	var panels []Panel
	if len(readings.HTTPClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.requests_per_minute", readings.HTTPClient)
		panels = append(panels, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.calls_per_minute", readings.GRPCClient)
		panels = append(panels, Panel{Label: "metrics.grpc_client", Charts: charts})
	}
	if sql := databasePanel(filters, readings.SQL, "metrics.sql", millisecondsPerSecond); sql != nil {
		panels = append(panels, *sql)
	}
	if redis := databasePanel(filters, readings.Redis, "metrics.redis", 1); redis != nil {
		panels = append(panels, *redis)
	}
	return panels
}

func systemPanels(filters filter.Selection, readings *storage.ServiceMetrics) []Panel {
	panels := []Panel{runtimePanel(filters, readings)}
	if readings == nil {
		return panels
	}
	if len(readings.Filesystems) > 0 {
		panels = append(panels, filesystemPanel(filters, readings.Filesystems))
	}
	if readings.Host != nil {
		panels = append(panels, hostPanel(filters, readings.Host))
	}
	return panels
}
