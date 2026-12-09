package activity

import (
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	activityBarFullHeight    = 100
	activityAxisWidth        = 100
	activityAxisQuarterCount = 4
	activityAxisMidpoint     = 2
	activityDay              = 24 * time.Hour
)

// Fragment contains the chart and its signal-specific bucket label.
type Fragment struct {
	// Activity is the chart rendered by the activity route.
	Activity *Activity
	// BucketLabel identifies the localized text for a single bucket.
	BucketLabel string
}

// Activity presents the matching count and its distribution for an applied search.
type Activity struct {
	// TickFormat is the localized time format key for the current resolution.
	TickFormat string

	// TooltipFormat formats tooltip times when the chart spans one UTC date.
	TooltipFormat string

	// IntervalUnit is the localized unit key for the time saved in IntervalSize.
	IntervalUnit string

	// Bars are ordered by event-time interval.
	Bars []Bar

	// Ticks label selected time boundaries across the chart.
	Ticks []Tick

	// Total is the exact number of matching records at the time of the query.
	Total int64

	// IntervalSize is the number of units in each full bucket.
	IntervalSize int64

	// TooltipPrecision rounds the displayed bounds for the bucket size.
	TooltipPrecision time.Duration
}

// Bar shows one event-time interval in the activity chart.
type Bar struct {
	// TooltipStart is the display boundary before or at the start of a minute bucket.
	TooltipStart time.Time

	// TooltipEnd is the display boundary after or at the end of a minute bucket.
	TooltipEnd time.Time

	// ActivityBucket carries the exact event-time bounds and match count.
	query.ActivityBucket

	// URL searches the applied filters within this exact bucket.
	URL string

	// Height is the percentage of the busiest bucket's count.
	Height int
}

// Tick labels the time at a bar boundary on the horizontal axis.
type Tick struct {
	// Time is the UTC boundary displayed under the chart.
	Time time.Time

	// Position is the boundary's percentage of chart width.
	Position int
}

// New scales the chart to the largest bucket and sums its counts.
// A nil input leaves the response without a chart.
func New(data *query.Activity, bucketURL func(start, end time.Time) string) *Activity {
	if data == nil {
		return nil
	}
	intervalSize, intervalUnit := activityInterval(data.Interval)
	activity := &Activity{
		Bars: make([]Bar, len(data.Buckets)), Ticks: activityTicks(data.Buckets),
		TickFormat: "logs.activity_tick_format", IntervalUnit: intervalUnit, IntervalSize: intervalSize,
		TooltipFormat: "15:04", TooltipPrecision: time.Minute,
	}
	if data.Interval < time.Minute {
		activity.TickFormat = "logs.event_format"
		activity.TooltipFormat = "15:04:05"
		activity.TooltipPrecision = time.Second
	}
	var peak int64
	for _, bucket := range data.Buckets {
		activity.Total += bucket.Count
		peak = max(peak, bucket.Count)
	}
	for index, bucket := range data.Buckets {
		bar := Bar{ActivityBucket: bucket, URL: bucketURL(bucket.StartTime, bucket.EndTime)}
		bar.TooltipStart, bar.TooltipEnd = activityTooltipBounds(bucket, activity.TooltipPrecision)
		if bucket.Count > 0 {
			bar.Height = max(1, int(float64(bucket.Count)/float64(peak)*activityBarFullHeight))
		}
		activity.Bars[index] = bar
	}
	return activity
}

func activityTooltipBounds(bucket query.ActivityBucket, precision time.Duration) (time.Time, time.Time) {
	step := precision.Duration()
	if precision == time.Second {
		return bucket.StartTime.Round(step), bucket.EndTime.Round(step)
	}
	end := bucket.EndTime.Truncate(step)
	if end.Before(bucket.EndTime) {
		end = end.Add(step)
	}
	return bucket.StartTime.Truncate(step), end
}

func activityInterval(width time.Duration) (int64, string) {
	switch {
	case width >= activityDay:
		return int64(width / activityDay), "logs.activity_days"
	case width >= time.Hour:
		return int64(width / time.Hour), "logs.activity_hours"
	case width >= time.Minute:
		return int64(width / time.Minute), "logs.activity_minutes"
	default:
		return int64(width / time.Second), "logs.activity_seconds"
	}
}

func activityTicks(buckets []query.ActivityBucket) []Tick {
	var segments int
	switch {
	case len(buckets) >= 2*activityAxisQuarterCount:
		segments = activityAxisQuarterCount
	case len(buckets) >= activityAxisQuarterCount:
		segments = activityAxisMidpoint
	default:
		segments = 1
	}

	ticks := make([]Tick, segments+1)
	for i := range segments {
		index := len(buckets) * i / segments
		ticks[i] = Tick{
			Time:     buckets[index].StartTime,
			Position: index * activityAxisWidth / len(buckets),
		}
	}
	ticks[segments] = Tick{Time: buckets[len(buckets)-1].EndTime, Position: activityAxisWidth}
	return ticks
}
