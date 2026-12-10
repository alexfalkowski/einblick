package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewDashboard prepares the controls and configured charts for a service.
func NewDashboard(filters Filters, configured services.Config, selected *services.Service, cutoff time.Time) *Dashboard {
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
	dashboard := &Dashboard{
		Filters: filters, Services: configured.IDs(), ServiceLabels: labels,
		navigationInstance: instance, configuredStart: cutoff,
	}
	if selected != nil {
		dashboard.configuredPanels = standardPanels(filters, selected, nil)
	}
	return dashboard
}

// Dashboard groups the selected service's metric charts, filters and navigation.
type Dashboard struct {
	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// Navigation links to signal searches for the displayed interval and service.
	Navigation timerange.Navigation
	// Services lists IDs with a configured dashboard.
	Services []string
	// ServiceLabels supplies optional display names for the service picker.
	ServiceLabels map[string]string
	// Results contains the readings and reporting instances from the completed query.
	Results Results

	configuredStart    time.Time
	navigationInstance string
	configuredPanels   Panels

	// Filters contains the exact selection and the browser presets.
	Filters Filters
}

// ClearResults discards readings and keeps the configured charts and controls.
func (d *Dashboard) ClearResults() {
	d.Results = Results{}
	d.SetLinks()
}

// SetLinks prepares navigation and instance choices once the response is known.
func (d *Dashboard) SetLinks() {
	d.Navigation = d.Filters.Navigation(d.Filters.Service, d.Filters.Protocol, d.navigationInstance)
	d.Instances = instances.New(d.Results.instanceIDs, "/metrics", d.Filters.queryValues(), d.Filters.Selection)
}

// RetentionStart returns the query cutoff when available, or the configured cutoff.
func (d *Dashboard) RetentionStart() time.Time {
	if d.Results.retentionStart.IsZero() {
		return d.configuredStart
	}
	return d.Results.retentionStart
}

// HasSamples reports whether the query found any readings for the dashboard.
func (d *Dashboard) HasSamples() bool {
	return d.Results.Panels != nil
}

// Panels returns charts with measured values when the query found readings.
func (d *Dashboard) Panels() Panels {
	if d.Results.Panels != nil {
		return *d.Results.Panels
	}
	return d.configuredPanels
}

// PartialRange reports whether local retention clipped the selected service's dashboard.
func (d *Dashboard) PartialRange() bool {
	return slices.Contains(d.Services, d.Filters.Service) && d.RetentionStart().After(d.Filters.StartTime)
}
