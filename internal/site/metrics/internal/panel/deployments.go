package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/fields"
)

const deploymentWidth = 5

// Deployment pairs deployment details with their position on a chart.
type Deployment struct {
	fields.Deployment
	// Position is the percentage of the time axis elapsed at occurrence.
	Position float64
	// BucketPosition places the event within the HTML chart's equal-width buckets.
	BucketPosition float64
	// Row keeps overlapping deployments individually inspectable.
	Row int
}

// DeploymentWidth is the maximum width of a deployment diamond as a percentage of the axis.
func (chart Chart) DeploymentWidth() int {
	return deploymentWidth
}

func (chart Chart) deployments(events []storage.Metadata) []Deployment {
	span := chart.End.Sub(chart.Start)

	var (
		deployments             = make([]Deployment, len(events))
		bucketIndex, next, rows int
	)
	for i, event := range events {
		position := percentScale * float64(event.EventTime.Sub(chart.Start)) / float64(span)

		// Events arrive in time order. Even a clipped edge bucket gets a full HTML column.
		for !event.EventTime.Before(chart.Buckets[bucketIndex].End) {
			bucketIndex++
		}
		bucket := chart.Buckets[bucketIndex]
		fraction := float64(event.EventTime.Sub(bucket.Start)) / float64(bucket.End.Sub(bucket.Start))
		bucketPosition := percentScale * (float64(bucketIndex) + fraction) / float64(len(chart.Buckets))

		// Reuse a row only when the deployments are clear on both axes.
		var row int
		if next < i && deployments[next].Position+deploymentWidth <= position &&
			deployments[next].BucketPosition+deploymentWidth <= bucketPosition {
			row = deployments[next].Row
			next++
		} else {
			rows++
			row = rows
		}

		deployments[i] = Deployment{
			Metadata: event, Position: position, BucketPosition: bucketPosition, Row: row,
		}
	}
	return deployments
}
