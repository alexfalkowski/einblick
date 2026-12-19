package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/fields"
)

const deploymentRowSpacing = 5

// Deployment pairs deployment details with their position on a chart.
type Deployment struct {
	fields.Deployment
	// Position is the percentage of the time axis elapsed at occurrence.
	Position float64
	// BucketPosition places the event within the HTML chart's equal-width buckets.
	BucketPosition float64
	// Row keeps overlapping deployments individually inspectable.
	Row int
	// BadgeWidth caps the badge at its nearest same-row neighbor on either axis.
	BadgeWidth float64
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
		width := float64(percentScale)
		if next < i && deployments[next].Position+deploymentRowSpacing <= position &&
			deployments[next].BucketPosition+deploymentRowSpacing <= bucketPosition {
			previous := &deployments[next]
			row = previous.Row
			width = min(position-previous.Position, bucketPosition-previous.BucketPosition)
			previous.BadgeWidth = min(previous.BadgeWidth, width)
			next++
		} else {
			rows++
			row = rows
		}

		deployments[i] = Deployment{
			Metadata: event, Position: position, BucketPosition: bucketPosition, Row: row, BadgeWidth: width,
		}
	}
	return deployments
}
