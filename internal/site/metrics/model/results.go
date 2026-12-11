package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Results contains the observed charts and the query's retention and instance data.
type Results struct {
	// Panels holds charts for a query that found readings.
	Panels *Panels

	retentionStart time.Time
	instanceIDs    []string
}

// SetMetrics builds charts for the configured transports, observed clients and system measurements.
func (d *Dashboard) SetMetrics(service *services.Service, readings *storage.ServiceMetrics) {
	filters := d.Filters
	if filters.StartTime.Before(readings.RetentionStart) {
		filters.StartTime = readings.RetentionStart
	}
	outbound := outboundPanels(filters, readings)
	results := Results{retentionStart: readings.RetentionStart, instanceIDs: readings.InstanceIDs}
	if len(readings.HTTP) > 0 || len(readings.GRPC) > 0 || len(outbound) > 0 ||
		len(readings.Runtime) > 0 || len(readings.Filesystems) > 0 || readings.Host != nil {
		panels := standardPanels(filters, service, readings)
		panels.Outbound = outbound
		if len(readings.Filesystems) > 0 {
			panels.System = append(panels.System, filesystemPanel(filters, readings.Filesystems))
		}
		if readings.Host != nil {
			panels.System = append(panels.System, hostPanel(filters, readings.Host))
		}
		results.Panels = &panels
	}
	d.Results = results
}
