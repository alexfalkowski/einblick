package otlp

import (
	"math"

	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// IsNumberValid checks the timestamp and value of a gauge or sum. Gauges have no interval.
func IsNumberValid(kind string, point *metrics.NumberDataPoint) bool {
	end := point.GetTimeUnixNano()
	if end == 0 {
		return false
	}
	validInterval := kind == Gauge || point.GetStartTimeUnixNano() <= end
	validValue := point.GetValue() != nil || NoRecordedValue(point.GetFlags())
	return validInterval && validValue
}

// IsHistogramValid checks the interval and, for recorded histograms, the sum, bounds and counts.
func IsHistogramValid(point *metrics.HistogramDataPoint) bool {
	end := point.GetTimeUnixNano()
	if end == 0 || point.GetStartTimeUnixNano() > end {
		return false
	}
	if NoRecordedValue(point.GetFlags()) {
		return true
	}
	validSum := point.GetCount() != 0 || point.GetSum() == 0
	return validSum && hasValidBuckets(point)
}

func hasValidBuckets(point *metrics.HistogramDataPoint) bool {
	bounds, counts := point.GetExplicitBounds(), point.GetBucketCounts()
	if len(counts) == 0 {
		return len(bounds) == 0
	}
	if len(counts) != len(bounds)+1 {
		return false
	}

	for i, bound := range bounds {
		nonFinite := math.IsNaN(bound) || math.IsInf(bound, 0)
		outOfOrder := i > 0 && bound <= bounds[i-1]
		if nonFinite || outOfOrder {
			return false
		}
	}
	remaining := point.GetCount()
	for _, count := range counts {
		if count > remaining {
			return false
		}
		remaining -= count
	}
	return remaining == 0
}
