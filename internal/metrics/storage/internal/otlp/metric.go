package otlp

import (
	"github.com/alexfalkowski/go-service/v3/strings"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// Gauge identifies an instantaneous numeric instrument in storage.
const Gauge = "gauge"

// Sum identifies a numeric sum instrument in storage.
const Sum = "sum"

// Histogram identifies an explicit-bucket histogram instrument in storage.
const Histogram = "histogram"

// IsTemporalityValid reports whether the instrument declares cumulative or delta aggregation.
func IsTemporalityValid(value metrics.AggregationTemporality) bool {
	return value == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE ||
		value == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA
}

// NoRecordedValue reports whether the source explicitly marked a reading as absent.
func NoRecordedValue(flags uint32) bool {
	return flags&uint32(metrics.DataPointFlags_DATA_POINT_FLAGS_NO_RECORDED_VALUE_MASK) != 0
}

// StringAttribute returns the value of the first matching attribute, or empty.
func StringAttribute(attrs []*common.KeyValue, key string) string {
	for _, attr := range attrs {
		if attr.GetKey() == key {
			return attr.GetValue().GetStringValue()
		}
	}
	return strings.Empty
}
