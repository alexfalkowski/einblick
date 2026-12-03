package storage

import (
	"math"

	"github.com/alexfalkowski/go-service/v3/strings"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

func (m *metricHeader) isValid() bool {
	return !strings.IsEmpty(m.metric.GetName()) && (m.kind == gaugeKind || isValidAggregationTemporality(m.temporality))
}

func hasNoRecordedValue(flags uint32) bool {
	return flags&uint32(metrics.DataPointFlags_DATA_POINT_FLAGS_NO_RECORDED_VALUE_MASK) != 0
}

func isValidHistogram(point *metrics.HistogramDataPoint) bool {
	return (point.GetCount() != 0 || point.GetSum() == 0) && hasValidBuckets(point)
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
		if math.IsNaN(bound) || math.IsInf(bound, 0) || (i > 0 && bound <= bounds[i-1]) {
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
