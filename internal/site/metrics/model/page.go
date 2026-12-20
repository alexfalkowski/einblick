package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/services"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/panel"
	"github.com/alexfalkowski/einblick/v2/internal/site/picker"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewDashboard prepares the controls for the selected service.
func NewDashboard(filters filter.Selection, configured services.Config, selected *services.Service, cutoff time.Time) *Dashboard {
	labels := make(map[string]string, len(configured))
	for _, service := range configured {
		if !strings.IsEmpty(service.DisplayName) {
			labels[service.ID] = service.DisplayName
		}
	}
	return &Dashboard{
		Filters:         filters,
		Services:        configured.IDs(),
		ServiceLabels:   labels,
		RetentionStart:  cutoff,
		configuredStart: cutoff,
		service:         selected,
	}
}

// Dashboard groups the selected service's metric charts, filters and navigation.
type Dashboard struct {
	// RetentionStart is the query cutoff or the configured cutoff for an empty response.
	RetentionStart time.Time

	configuredStart time.Time

	// ServiceLabels supplies optional display names for the service picker.
	ServiceLabels map[string]string
	// Panels contains the charts to render. Nil displays the empty state.
	Panels *panel.Panels

	service *services.Service

	// Navigation links to signal searches for the displayed interval and service.
	Navigation timerange.Navigation
	// QueryURL reloads the applied dashboard selection.
	QueryURL string
	// Instances offers reporting IDs for the applied service and interval.
	Instances picker.Links
	// Services lists IDs with a configured dashboard.
	Services []string

	// Filters contains the exact selection and the browser presets.
	Filters filter.Selection
}

// ClearResults prepares the configured empty plots and controls for a timeout.
func (d *Dashboard) ClearResults() {
	d.SetMetrics(nil)
}

// SetMetrics prepares the dashboard for rendering. Nil readings use the
// configured charts and retention cutoff.
func (d *Dashboard) SetMetrics(readings *storage.ServiceMetrics) {
	d.Panels = panel.Build(d.Filters, d.service, readings)
	d.RetentionStart = d.configuredStart
	var ids []string
	if readings != nil {
		ids = readings.InstanceIDs
		if !readings.RetentionStart.IsZero() {
			d.RetentionStart = readings.RetentionStart
		}
	}

	// Encode the filter in links only once the query has left admission.
	var instance string
	if strings.IsEmpty(d.Filters.Instance) && d.service != nil {
		instance = d.service.ResourceAttributes["service.instance.id"]
	} else {
		instance = d.Filters.Instance
	}
	d.Navigation = d.Filters.Navigation(d.Filters.Service, d.Filters.Protocol, instance)
	d.QueryURL = d.Filters.ReloadURL()
	d.Instances = picker.New("instance", ids, "/metrics", d.Filters.Values(), d.Filters.Selection)
}

// PartialRange reports whether local retention clipped the selected service's dashboard.
func (d *Dashboard) PartialRange() bool {
	return slices.Contains(d.Services, d.Filters.Service) && d.RetentionStart.After(d.Filters.StartTime)
}
