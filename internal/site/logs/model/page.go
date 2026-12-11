package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/logs/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/instances"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/logs/internal/row"
	"github.com/alexfalkowski/einblick/v2/internal/site/timerange"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/time"
)

// NewLogPage keeps the applied search for the results or a timeout response.
func NewLogPage(search filter.Search, services []string, cutoff time.Time, maxRange time.Duration) *LogPage {
	return &LogPage{
		search: search, configuredStart: cutoff, Services: services, maxRange: maxRange,
	}
}

// LogPage presents the log search controls, matching rows and optional activity chart.
type LogPage struct {
	// RetentionStart is the query cutoff or the configured cutoff on timeout.
	RetentionStart time.Time

	configuredStart time.Time

	// Instances offers reporting IDs for the applied service and interval.
	Instances instances.Picker
	// Results contains the data from the completed query.
	Results Results
	// Services contains the names available in the service filter.
	Services []string
	// Navigation carries the service and applied time range between views.
	Navigation timerange.Navigation
	// QueryURL opens the first page with the current filters and time selection.
	QueryURL string

	// ActivityURL counts matching logs over the applied filters and exact interval.
	ActivityURL string
	// Filters contains the active selections as displayed in the form.
	Filters filter.Controls

	search   filter.Search
	maxRange time.Duration
}

// Results holds the rows, activity and continuation for a completed search.
type Results struct {
	// Activity contains the chart for a full page or an in-page search.
	Activity *activity.Activity
	// NextURL continues the current search. It is empty on the last page.
	NextURL string
	// Rows contains matching logs in newest-first order.
	Rows []row.Log
}

// SetResults builds the rows, chart and links after the repository read completes.
func (l *LogPage) SetResults(ctx context.Context, records *storage.LogRecords, buckets *query.Activity) error {
	rows, err := row.Build(ctx, records.Logs, l.search)
	if err != nil {
		return err
	}

	l.Results = Results{
		Rows: rows, Activity: activity.New(buckets, l.search.BucketURL), NextURL: l.search.NextURL(records.NextPageToken),
	}
	l.prepareResponse(records.InstanceIDs, records.RetentionStart)
	return nil
}

// ClearResults prepares the submitted controls and empty results for a timeout.
func (l *LogPage) ClearResults() {
	l.Results = Results{}
	l.prepareResponse(nil, l.configuredStart)
}

// PartialRange reports whether local retention clipped the log search.
func (l *LogPage) PartialRange() bool {
	return l.RetentionStart.After(l.Filters.StartTime)
}

func (l *LogPage) prepareResponse(instanceIDs []string, cutoff time.Time) {
	l.RetentionStart = cutoff
	if cutoff.IsZero() {
		l.RetentionStart = l.configuredStart
	}
	l.Filters = l.search.Controls(l.maxRange)
	l.Navigation = l.search.Time.Navigation(l.Filters.ServiceName, l.Filters.Protocol, l.Filters.Instance)
	l.QueryURL = l.search.ReloadURL(l.maxRange)
	l.ActivityURL = l.search.ActivityURL()
	l.Instances = l.search.InstancePicker(instanceIDs)
}
