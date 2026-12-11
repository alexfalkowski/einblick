package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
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

func standardPanels(filters Filters, service *services.Service, readings *storage.ServiceMetrics) Panels {
	var panels Panels
	transports := filters.transports(service)
	if slices.Contains(transports, "http") {
		charts := serverRequestCharts(filters, "http", readings)
		panels.Inbound = append(panels.Inbound, Panel{Label: "metrics.http", Protocol: "http", Charts: charts})
	}
	if slices.Contains(transports, "grpc") {
		charts := serverRequestCharts(filters, "grpc", readings)
		panels.Inbound = append(panels.Inbound, Panel{Label: "metrics.grpc", Protocol: "grpc", Charts: charts})
	}
	panels.System = []Panel{runtimePanel(filters, readings)}
	return panels
}

func outboundPanels(filters Filters, readings *storage.ServiceMetrics) []Panel {
	var panels []Panel
	if len(readings.HTTPClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.requests_per_second", readings.HTTPClient)
		panels = append(panels, Panel{Label: "metrics.http_client", Charts: charts})
	}
	if len(readings.GRPCClient) > 0 {
		charts := outboundRequestCharts(filters, "metrics.calls_per_second", readings.GRPCClient)
		panels = append(panels, Panel{Label: "metrics.grpc_client", Charts: charts})
	}
	panels = appendDatabasePanels(panels, filters, readings.SQL, "metrics.sql", millisecondsPerSecond)
	panels = appendDatabasePanels(panels, filters, readings.Redis, "metrics.redis", 1)
	return panels
}
