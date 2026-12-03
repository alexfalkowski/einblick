package storage

import (
	"github.com/alexfalkowski/go-service/v3/strings"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// Metric identifies a native instrument. Points of one instrument can belong to many series.
type Metric struct {
	// Service is the exact OTLP resource service.name.
	Service string

	// ScopeName is the original OTLP instrumentation scope name.
	ScopeName string

	// ScopeVersion is the original OTLP instrumentation scope version, if supplied.
	ScopeVersion string

	// Name is the instrument name reported by the exporter.
	Name string

	// Unit is the instrument's original OTLP unit, which may be empty.
	Unit string

	// Kind is gauge, sum or histogram.
	Kind string

	// Temporality is the reported temporality for sums and histograms.
	Temporality metrics.AggregationTemporality

	// Monotonic reports whether a sum can only increase within its interval.
	Monotonic bool
}

// Calculation is the operation to apply to each time bucket.
type Calculation string

// LastValue reads the latest numeric observation in a bucket.
const LastValue Calculation = "last_value"

// Rate reads the rate of increase of a sum or the rate of histogram observations.
const Rate Calculation = "rate"

// Percentiles estimates p50, p95 and p99 of histogram observations.
const Percentiles Calculation = "percentiles"

const (
	gaugeKind     = "gauge"
	sumKind       = "sum"
	histogramKind = "histogram"
)

func (m Metric) allows(calculation Calculation) bool {
	if strings.IsEmpty(m.Name) || !m.hasValidType() {
		return false
	}

	switch calculation {
	case LastValue:
		return m.Kind == gaugeKind || m.Kind == sumKind
	case Rate:
		return m.Kind == histogramKind || (m.Kind == sumKind && m.Monotonic)
	case Percentiles:
		return m.Kind == histogramKind
	}
	return false
}

func (m Metric) hasValidType() bool {
	switch m.Kind {
	case gaugeKind:
		return !m.Monotonic && m.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_UNSPECIFIED
	case histogramKind:
		return !m.Monotonic && isValidAggregationTemporality(m.Temporality)
	case sumKind:
		return isValidAggregationTemporality(m.Temporality)
	default:
		return false
	}
}

func isValidAggregationTemporality(value metrics.AggregationTemporality) bool {
	return value == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE ||
		value == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA
}

func (m Metric) calculationUnit(calculation Calculation) string {
	if calculation != Rate {
		return m.Unit
	}
	if m.Kind == histogramKind || strings.IsEmpty(m.Unit) {
		return "1/s"
	}
	return m.Unit + "/s"
}
