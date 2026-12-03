package storage

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/strings"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// resourceHeader holds the resource columns shared by its instrumentation scopes.
type resourceHeader struct {
	// group supplies the original OTLP resource and schema URL.
	group *metrics.ResourceMetrics

	// attributes are normalized for series identification.
	attributes []map[string]any

	// id is assigned when the first new point needs this header.
	id int64
}

// scopeHeader holds the instrumentation scope columns shared by its metrics.
type scopeHeader struct {
	// resource identifies the resource that reported this scope.
	resource *resourceHeader

	// group supplies the original instrumentation scope and schema URL.
	group *metrics.ScopeMetrics

	// attributes are normalized for series identification.
	attributes []map[string]any

	// id is assigned when the first new point needs this header.
	id int64
}

// metricHeader contains the descriptor columns shared by all points in one OTLP Metric.
type metricHeader struct {
	// scope identifies the instrumentation scope that reported the metric.
	scope *scopeHeader

	// kind identifies gauge, sum or explicit histogram data.
	kind string

	// metric supplies the original instrument metadata for stored points.
	metric *metrics.Metric

	// identity caches the shared part of the series key across points.
	identity []byte

	// id identifies the descriptor after its first point is inserted.
	id int64

	// temporality is reported for sums and histograms.
	temporality metrics.AggregationTemporality

	// monotonic is the producer's monotonicity flag for sums.
	monotonic bool
}

// descriptor preserves the instrument metadata without copying its data points.
func (m *metricHeader) descriptor() *metrics.Metric {
	metric := m.metric
	header := &metrics.Metric{
		Name: metric.GetName(), Unit: metric.GetUnit(),
		Description: metric.GetDescription(), Metadata: metric.GetMetadata(),
	}
	switch m.kind {
	case gaugeKind:
		header.Data = &metrics.Metric_Gauge{Gauge: &metrics.Gauge{}}
	case sumKind:
		header.Data = &metrics.Metric_Sum{Sum: &metrics.Sum{AggregationTemporality: m.temporality, IsMonotonic: m.monotonic}}
	case histogramKind:
		header.Data = &metrics.Metric_Histogram{Histogram: &metrics.Histogram{AggregationTemporality: m.temporality}}
	}
	return header
}

// storeHeaders assigns row IDs only when inserting the first new point in a group.
func (b *exportTx) storeHeaders(ctx context.Context, metric *metricHeader) error {
	if metric.id != 0 {
		return nil
	}
	scope := metric.scope
	resource := scope.resource
	if resource.id == 0 {
		group := resource.group
		header := &metrics.ResourceMetrics{Resource: group.GetResource(), SchemaUrl: group.GetSchemaUrl()}
		attrs := header.GetResource().GetAttributes()
		err := b.insertHeader(ctx, "queries/insert_resource.sql", &resource.id, header,
			stringAttribute(attrs, "service.name"), stringAttribute(attrs, "service.instance.id"))
		if err != nil {
			return err
		}
	}
	if scope.id == 0 {
		group := scope.group
		header := &metrics.ScopeMetrics{Scope: group.GetScope(), SchemaUrl: group.GetSchemaUrl()}
		err := b.insertHeader(ctx, "queries/insert_scope.sql", &scope.id, header,
			resource.id, header.GetScope().GetName(), header.GetScope().GetVersion())
		if err != nil {
			return err
		}
	}
	descriptor := metric.descriptor()
	return b.insertHeader(ctx, "queries/insert_descriptor.sql", &metric.id, descriptor,
		scope.id, descriptor.GetName(), descriptor.GetUnit(), metric.kind, int32(metric.temporality), metric.monotonic)
}

func (b *exportTx) insertHeader(ctx context.Context, statement string, id *int64, header proto.Message, args ...any) error {
	content, err := encodeJSON(header)
	if err != nil {
		return err
	}
	return b.tx.QueryRowContext(ctx, b.repository.statements.MustLookup(statement), append(args, content)...).Scan(id)
}

func stringAttribute(attrs []*common.KeyValue, key string) string {
	for _, attr := range attrs {
		if attr.GetKey() == key {
			return attr.GetValue().GetStringValue()
		}
	}
	return strings.Empty
}
