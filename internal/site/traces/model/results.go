package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/site/activity"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/filter"
	"github.com/alexfalkowski/einblick/v2/internal/site/traces/internal/row"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/einblick/v2/internal/traces/storage"
	"github.com/alexfalkowski/go-service/v4/time"
)

// Results holds the search and lookup associated with a trace page.
type Results struct {
	// Search contains the matches or an error for the background search.
	Search *SearchResults
	// Waterfall contains the selected trace, including lookups with no retained spans.
	Waterfall *row.Waterfall
}

// SearchResults contains a completed trace search or its unavailable range.
type SearchResults struct {
	// ErrorLabel identifies the message when a saved trace opens over an unavailable search.
	ErrorLabel string
	// Activity counts one matching root span per trace over the search range.
	Activity *activity.Activity
	// NextURL is empty at exhaustion.
	NextURL string
	// Traces contains the latest matching root span per trace in search order.
	Traces []row.TraceRow

	retentionStart time.Time
	instanceIDs    []string
	operations     []string
}

// SetSearch attaches the rows and activity for the page's background search.
func (p *TracePage) SetSearch(search filter.Search, summaries *storage.TraceSummaries, buckets *query.Activity) {
	p.Results.Search = &SearchResults{
		Traces:         row.BuildSummaries(summaries.Rows, search),
		NextURL:        search.NextURL(summaries.NextPageToken),
		Activity:       activity.New(buckets, search.BucketURL),
		retentionStart: summaries.RetentionStart,
		instanceIDs:    summaries.InstanceIDs,
		operations:     summaries.Operations,
	}
}
