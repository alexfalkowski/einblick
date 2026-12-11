package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/go-service/v3/slices"
)

// Panels groups a service's charts by the work they measure.
type Panels struct {
	// Inbound contains the selected server panels.
	Inbound []Panel
	// Outbound contains client panels with observations in the selected range.
	Outbound []Panel
	// System contains Go runtime and any observed filesystem or host charts.
	System []Panel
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

// Build assembles the chart groups for a service. Nil readings request the
// configured empty plots for a timeout. A completed query with no readings
// returns nil so the page can show its empty state.
func Build(filters filter.Selection, service *services.Service, readings *storage.ServiceMetrics) *Panels {
	if service == nil {
		return nil
	}

	var outbound []Panel
	if readings != nil {
		if filters.StartTime.Before(readings.RetentionStart) {
			filters.StartTime = readings.RetentionStart
		}
		outbound = outboundPanels(filters, readings)
		if len(readings.HTTP) == 0 && len(readings.GRPC) == 0 && len(outbound) == 0 &&
			len(readings.Runtime) == 0 && len(readings.Filesystems) == 0 && readings.Host == nil {
			return nil
		}
	}

	return &Panels{
		Inbound:  inboundPanels(filters, service, readings),
		Outbound: outbound,
		System:   systemPanels(filters, readings),
	}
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
		charts := outboundRequestCharts(filters, "metrics.requests_per_second", readings.HTTPClient)
		panels = append(panels, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.calls_per_second", readings.GRPCClient)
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
