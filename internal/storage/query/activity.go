package query

import "github.com/alexfalkowski/go-service/v3/time"

const (
	// maxActivityBuckets bounds results for ranges longer than an hour.
	maxActivityBuckets = 60
	day                = 24 * time.Hour
)

// Activity counts events in UTC-aligned time buckets.
type Activity struct {
	// Buckets cover the requested interval, including buckets with zero matches.
	Buckets []ActivityBucket

	// Interval is the full width before clipping the two edge buckets.
	Interval time.Duration
}

// ActivityBucket counts matching events in one part of the requested interval.
type ActivityBucket struct {
	// StartTime is the inclusive event-time bound.
	StartTime time.Time

	// EndTime is the exclusive event-time bound.
	EndTime time.Time

	// Count includes every matching record in the bucket.
	Count int64
}

// NewActivity builds UTC-aligned buckets clipped to the search range.
// A zero minimum keeps the standard bucket width for the range.
func NewActivity(start, end time.Time, minimum time.Duration) *Activity {
	width := max(minimum, activityWidth(time.Duration(end.Sub(start))))
	origin := start.Truncate(width.Duration())
	return &Activity{Interval: width, Buckets: activityBuckets(start, end, origin, width)}
}

func activityBuckets(startTime, endTime, origin time.Time, width time.Duration) []ActivityBucket {
	// Count the clipped first bucket separately so the remaining interval fits in a duration.
	count := 1
	if remaining := endTime.Sub(origin.Add(width.Duration())); remaining > 0 {
		count += int(1 + (remaining-1)/width.Duration())
	}

	buckets := make([]ActivityBucket, count)
	start := origin
	for i := range buckets {
		var first time.Time
		if start.Before(startTime) {
			first = startTime
		} else {
			first = start
		}

		end := start.Add(width.Duration())

		var last time.Time
		if endTime.Before(end) {
			last = endTime
		} else {
			last = end
		}

		buckets[i] = ActivityBucket{StartTime: first, EndTime: last}
		start = end
	}
	return buckets
}

func activityWidth(span time.Duration) time.Duration {
	// Leave room for a clipped first bucket when the search starts between UTC boundaries.
	minimum := (span-1)/(maxActivityBuckets-1) + 1
	// Keep minute detail through one hour, allowing both partial edge minutes.
	if span <= time.Hour {
		minimum = min(minimum, time.Minute)
	}

	for _, width := range []time.Duration{time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour, day} {
		if width >= minimum {
			return width
		}
	}
	return ((minimum-1)/day + 1) * day
}
