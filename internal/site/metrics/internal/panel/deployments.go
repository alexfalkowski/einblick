package panel

import (
	"github.com/alexfalkowski/einblick/v3/internal/events/storage"
	"github.com/alexfalkowski/einblick/v3/internal/site/fields"
)

// Deployment pairs deployment details with their position on a chart.
type Deployment struct {
	// Event supplies the action label and deployment details shown on the chart.
	fields.Event
	// Position is the percentage of the time axis elapsed at occurrence.
	Position float64
	// BucketPosition places the event within the HTML chart's equal-width buckets.
	BucketPosition float64
}

func (chart Chart) deployments(events []storage.Metadata) []Deployment {
	span := chart.End.Sub(chart.Start)

	deployments := make([]Deployment, len(events))
	var bucketIndex int
	for i, event := range events {
		position := percentScale * float64(event.EventTime.Sub(chart.Start)) / float64(span)

		// Events arrive in time order. Even a clipped edge bucket gets a full HTML column.
		for !event.EventTime.Before(chart.Buckets[bucketIndex].End) {
			bucketIndex++
		}
		bucket := chart.Buckets[bucketIndex]
		fraction := float64(event.EventTime.Sub(bucket.Start)) / float64(bucket.End.Sub(bucket.Start))
		bucketPosition := percentScale * (float64(bucketIndex) + fraction) / float64(len(chart.Buckets))

		deployments[i] = Deployment{Metadata: event, Position: position, BucketPosition: bucketPosition}
	}
	return deployments
}
