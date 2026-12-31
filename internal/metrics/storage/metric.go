package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/go-service/v4/strings"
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

// Supports reports whether the instrument can produce the requested calculation.
func (m Metric) Supports(calculation Calculation) bool {
	if !m.IsValid() {
		return false
	}

	switch calculation {
	case LastValue:
		return m.Kind == otlp.Gauge || m.Kind == otlp.Sum
	case Rate:
		counter := m.Kind == otlp.Sum && m.Monotonic
		return m.Kind == otlp.Histogram || counter
	case Percentiles:
		return m.Kind == otlp.Histogram
	}
	return false
}

// IsValid checks the instrument name, kind, temporality and monotonicity for ingestion and queries.
func (m Metric) IsValid() bool {
	if strings.IsEmpty(m.Name) {
		return false
	}

	switch m.Kind {
	case otlp.Gauge:
		unspecified := m.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_UNSPECIFIED
		return !m.Monotonic && unspecified
	case otlp.Histogram:
		return !m.Monotonic && otlp.IsTemporalityValid(m.Temporality)
	case otlp.Sum:
		return otlp.IsTemporalityValid(m.Temporality)
	default:
		return false
	}
}

// CalculationUnit returns the unit of the requested calculation.
func (m Metric) CalculationUnit(calculation Calculation) string {
	if calculation != Rate {
		return m.Unit
	}
	if m.Kind == otlp.Histogram || strings.IsEmpty(m.Unit) {
		return "1/s"
	}
	return m.Unit + "/s"
}
