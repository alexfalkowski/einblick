package ingest

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage/internal/otlp"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/time"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// NewWriter uses the live database and SQL loaded by the metric repository.
func NewWriter(db *duck.DB, statements query.Set) *Writer {
	return &Writer{db: db, statements: statements}
}

// Writer validates and persists metric exports.
type Writer struct {
	// db supplies the transaction for each export.
	db *duck.DB

	// statements contains the metric write and replay SQL.
	statements query.Set
}

// Add commits accepted points atomically before returning their counts.
func (w *Writer) Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (Counts, error) {
	batch := exportTx{writer: w, indices: make(map[pointIdentity]int), receivedNS: time.Now().UnixNano()}
	for _, resource := range req.GetResourceMetrics() {
		if err := ctx.Err(); err != nil {
			return Counts{}, err
		}
		if err := batch.collectResource(ctx, resource); err != nil {
			return Counts{}, err
		}
	}

	if err := ctx.Err(); err != nil {
		return Counts{}, err
	}

	if len(batch.groups) == 0 {
		return batch.counts, nil
	}

	if err := batch.store(ctx); err != nil {
		return Counts{}, err
	}
	return batch.counts, nil
}

// exportTx writes one export atomically and counts its point outcomes.
type exportTx struct {
	// writer supplies the live database and metric statements.
	writer *Writer

	// tx looks up replays and writes new points and their headers atomically.
	tx *sql.Tx

	// indices maps each identity to its position in groups.
	indices map[pointIdentity]int

	// groups follows the first occurrence of each valid identity in the export.
	groups []pointGroup

	// receivedNS is the server receipt timestamp shared by the export's points.
	receivedNS int64

	// counts records the disposition of points processed in the export.
	counts Counts
}

func (b *exportTx) collectResource(ctx context.Context, group *metrics.ResourceMetrics) error {
	resource := &resourceHeader{group: group}
	for _, scopeGroup := range group.GetScopeMetrics() {
		if err := ctx.Err(); err != nil {
			return err
		}

		scope := &scopeHeader{resource: resource, group: scopeGroup}
		for _, metric := range scopeGroup.GetMetrics() {
			if err := ctx.Err(); err != nil {
				return err
			}

			if err := b.collectMetric(ctx, scope, metric); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *exportTx) collectMetric(ctx context.Context, scope *scopeHeader, metric *metrics.Metric) error {
	header := metricHeader{scope: scope, metric: metric}
	var numbers []*metrics.NumberDataPoint
	var histograms []*metrics.HistogramDataPoint
	switch data := metric.GetData().(type) {
	case *metrics.Metric_Gauge:
		header.kind = otlp.Gauge
		numbers = data.Gauge.GetDataPoints()
	case *metrics.Metric_Sum:
		header.kind = otlp.Sum
		header.temporality = data.Sum.GetAggregationTemporality()
		header.monotonic = data.Sum.GetIsMonotonic()
		numbers = data.Sum.GetDataPoints()
	case *metrics.Metric_Histogram:
		header.kind = otlp.Histogram
		header.temporality = data.Histogram.GetAggregationTemporality()
		histograms = data.Histogram.GetDataPoints()
	case *metrics.Metric_ExponentialHistogram:
		b.counts.Unsupported += len(data.ExponentialHistogram.GetDataPoints())
	case *metrics.Metric_Summary:
		b.counts.Unsupported += len(data.Summary.GetDataPoints())
	}

	count := len(numbers) + len(histograms)
	if count == 0 {
		return nil
	}
	if !header.isValid() {
		b.counts.Invalid += count
		return nil
	}

	if len(numbers) > 0 {
		return b.collectNumbers(ctx, &header, numbers)
	}
	return b.collectHistograms(ctx, &header, histograms)
}

func (b *exportTx) collectNumbers(ctx context.Context, metric *metricHeader, points []*metrics.NumberDataPoint) error {
	for _, point := range points {
		if err := ctx.Err(); err != nil {
			return err
		}

		start, end := point.GetStartTimeUnixNano(), point.GetTimeUnixNano()
		if metric.kind == otlp.Gauge {
			// The row key uses collection time alone. The point still carries its original start.
			start = 0
		}
		if end == 0 || start > end || (point.GetValue() == nil && !otlp.NoRecordedValue(point.GetFlags())) {
			b.counts.Invalid++
			continue
		}

		if err := b.collectPoint(metric, start, point); err != nil {
			return err
		}
	}
	return nil
}

func (b *exportTx) collectHistograms(ctx context.Context, metric *metricHeader, points []*metrics.HistogramDataPoint) error {
	for _, point := range points {
		if err := ctx.Err(); err != nil {
			return err
		}

		start, end := point.GetStartTimeUnixNano(), point.GetTimeUnixNano()
		if end == 0 || start > end || (!otlp.NoRecordedValue(point.GetFlags()) && !isHistogramValid(point)) {
			b.counts.Invalid++
			continue
		}

		if err := b.collectPoint(metric, start, point); err != nil {
			return err
		}
	}
	return nil
}

// metricPoint is the OTLP data shared by numeric and histogram points during storage.
type metricPoint interface {
	proto.Message
	GetAttributes() []*common.KeyValue
	GetExemplars() []*metrics.Exemplar
	GetTimeUnixNano() uint64
}
