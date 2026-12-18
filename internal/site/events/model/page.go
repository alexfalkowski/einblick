package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/events/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	v05 "github.com/cdevents/sdk-go/pkg/api/v05"
)

// NewPage prepares the applied search controls before reading the events.
func NewPage(search filter.Search, services []string, cutoff time.Time, maxRange time.Duration) *Page {
	return &Page{
		Filters:  Controls{Search: search, Controls: search.Controls(search.KeepExactBounds, maxRange)},
		Services: services, RetentionStart: cutoff, maxRange: maxRange,
	}
}

// Page contains the applied controls and the matching deployment history.
type Page struct {
	// RetentionStart is the query cutoff or the configured cutoff on timeout.
	RetentionStart time.Time
	// Navigation carries the selected service and time range between views.
	Navigation timerange.Navigation
	// Activity is the distribution of all matches over the retained interval.
	Activity *activity.Activity
	// ActivityURL supplies the exact search filters for selecting a chart range.
	ActivityURL string
	// Rows lists matching deployments by occurrence time, newest first.
	Rows []Deployment
	// Services lists the service names in catalog order for the filter.
	Services []string
	// NextURL continues the same search with exact bounds. It is empty on the last page.
	NextURL string
	// Filters keeps the submitted selections visible even when the search times out.
	Filters Controls

	// maxRange determines the default window for the Events reload link.
	maxRange time.Duration
}

// SetEvents stores the matching rows, their continuation and any activity counts.
func (p *Page) SetEvents(found *storage.Events, buckets *query.Activity) {
	// The drawer links preserve the displayed bounds and only the event's service.
	selection := timerange.Selection{StartTime: p.Filters.StartTime, EndTime: p.Filters.EndTime}
	p.Rows = make([]Deployment, len(found.Events))
	for i, event := range found.Events {
		links := selection.Navigation(event.ServiceName, strings.Empty, strings.Empty)
		p.Rows[i] = Deployment{Metadata: event, LogsURL: links.Logs, TracesURL: links.Traces}
	}
	p.NextURL = p.Filters.Search.NextURL(found.NextPageToken)
	p.RetentionStart = found.RetentionStart
	p.Activity = activity.New(buckets, p.Filters.Search.BucketURL)
	p.prepareNavigation()
}

// PartialRange reports whether local retention clipped the search.
func (p *Page) PartialRange() bool {
	return p.RetentionStart.After(p.Filters.StartTime)
}

// ClearResults retains the submitted controls when a full-page search times out.
func (p *Page) ClearResults() {
	p.Rows, p.NextURL = nil, strings.Empty
	p.Activity = nil
	p.prepareNavigation()
}

// Build links only for rendered pages so queued searches retain no encoded copies of the filters.
func (p *Page) prepareNavigation() {
	p.Navigation = p.Filters.Navigation(p.Filters.Search.ServiceName, strings.Empty, strings.Empty)
	p.Navigation.Events = p.Filters.Search.ReloadURL(p.maxRange)
	p.ActivityURL = p.Filters.Search.BucketURL(p.Filters.StartTime, p.Filters.EndTime)
}

// Controls exposes the shared time picker values and the deployment filters.
type Controls struct {
	timerange.Controls
	// Search holds the deployment-specific filters and pagination settings.
	Search filter.Search
}

// Deployment pairs stored metadata with the row's investigation links.
type Deployment struct {
	// Metadata supplies the deployment details shown in the row and drawer.
	storage.Metadata
	// LogsURL opens service-wide logs for the exact search interval.
	LogsURL string
	// TracesURL opens service-wide traces for the exact search interval.
	TracesURL string
}

// ActionLabel maps the supported CDEvents types to localized action labels.
func (d Deployment) ActionLabel() string {
	switch d.Type {
	case v05.ServiceDeployedEventType.String():
		return "events.deployed"
	case v05.ServiceUpgradedEventType.String():
		return "events.upgraded"
	case v05.ServiceRolledbackEventType.String():
		return "events.rolled_back"
	default:
		return strings.Empty
	}
}
