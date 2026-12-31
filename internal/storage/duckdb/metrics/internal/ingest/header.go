package ingest

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/otlp"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// resourceHeader holds the resource columns shared by its instrumentation scopes.
type resourceHeader struct {
	// group supplies the original OTLP resource and schema URL.
	group *metrics.ResourceMetrics

	// attributes are normalized for series identification.
	attributes []map[string]any

	// id identifies the resource row for the new points in this export.
	id int64
}

// scopeHeader holds the instrumentation scope columns shared by its metrics.
type scopeHeader struct {
	resource *resourceHeader

	// group supplies the original instrumentation scope and schema URL.
	group *metrics.ScopeMetrics

	// attributes are normalized for series identification.
	attributes []map[string]any

	// id identifies the scope row for the new points in this export.
	id int64
}

// metricHeader contains the descriptor columns shared by all points in one OTLP Metric.
type metricHeader struct {
	scope *scopeHeader

	// kind identifies gauge, sum or explicit histogram data.
	kind string

	metric *metrics.Metric

	// identity caches the shared part of the series key across points.
	identity []byte

	// id identifies the descriptor row for the new points in this export.
	id int64

	// temporality is reported for sums and histograms.
	temporality metrics.AggregationTemporality

	// monotonic is the producer's monotonicity flag for sums.
	monotonic bool
}

func (m *metricHeader) isValid() bool {
	instrument := storage.Metric{
		Name: m.metric.GetName(), Kind: m.kind, Temporality: m.temporality, Monotonic: m.monotonic,
	}
	return instrument.IsValid()
}

// descriptor preserves the instrument metadata without copying its data points.
func (m *metricHeader) descriptor() *metrics.Metric {
	metric := m.metric
	header := &metrics.Metric{
		Name: metric.GetName(), Unit: metric.GetUnit(),
		Description: metric.GetDescription(), Metadata: metric.GetMetadata(),
	}
	switch m.kind {
	case otlp.Gauge:
		header.Data = &metrics.Metric_Gauge{Gauge: &metrics.Gauge{}}
	case otlp.Sum:
		header.Data = &metrics.Metric_Sum{Sum: &metrics.Sum{AggregationTemporality: m.temporality, IsMonotonic: m.monotonic}}
	case otlp.Histogram:
		header.Data = &metrics.Metric_Histogram{Histogram: &metrics.Histogram{AggregationTemporality: m.temporality}}
	}
	return header
}
