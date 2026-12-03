package storage

import (
	"embed"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	duck "github.com/alexfalkowski/einblick/v2/internal/database/sql"
	"github.com/alexfalkowski/einblick/v2/internal/telemetry/logger"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/time"
	collector "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

//go:embed queries
var queries embed.FS

// NewRepository loads the metric SQL and composes diagnostics. Start and
// migrate db before using the repository.
func NewRepository(cfg *query.Config, admission *query.Admission, db *duck.DB, log *logger.Logger) (Repository, error) {
	statements, err := query.Load(queries, "queries")
	if err != nil {
		return nil, err
	}
	repo := &repository{config: cfg, admission: admission, db: db, statements: statements}
	return &loggingRepository{Repository: repo, logger: log}, nil
}

type repository struct {
	// config supplies the shared bounds and page size limits for telemetry reads.
	config *query.Config

	// admission shares query concurrency and deadlines with logs and traces.
	admission *query.Admission

	// db is the live DuckDB volume shared by telemetry signals.
	db *duck.DB

	// statements holds the embedded SQL for metric persistence and reads.
	statements query.Set
}

func (r *repository) Add(ctx context.Context, req *collector.ExportMetricsServiceRequest) (PointCounts, error) {
	batch := exportTx{repository: r, receivedNS: time.Now().UnixNano()}
	defer batch.rollback()

	for _, resource := range req.GetResourceMetrics() {
		if err := ctx.Err(); err != nil {
			return PointCounts{}, err
		}
		if err := batch.writeResource(ctx, resource); err != nil {
			return PointCounts{}, err
		}
	}
	if err := ctx.Err(); err != nil {
		return PointCounts{}, err
	}
	if batch.tx != nil {
		if err := batch.tx.Commit(); err != nil {
			return PointCounts{}, errors.Prefix("metrics: commit", err)
		}
	}
	return batch.counts, nil
}

// exportTx writes one export atomically and counts its point outcomes.
type exportTx struct {
	// repository supplies the live database and metric statements.
	repository *repository

	// tx is opened on the first valid write in the export.
	tx *sql.Tx

	// receivedNS is the server receipt timestamp shared by the export's points.
	receivedNS int64

	// counts records the disposition of points processed in the export.
	counts PointCounts
}

func (b *exportTx) rollback() {
	if b.tx != nil {
		_ = b.tx.Rollback()
	}
}

func (b *exportTx) writeResource(ctx context.Context, group *metrics.ResourceMetrics) error {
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
			if err := b.writeMetric(ctx, scope, metric); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *exportTx) writeMetric(ctx context.Context, scope *scopeHeader, metric *metrics.Metric) error {
	header := metricHeader{scope: scope, metric: metric}
	var numbers []*metrics.NumberDataPoint
	var histograms []*metrics.HistogramDataPoint
	switch data := metric.GetData().(type) {
	case *metrics.Metric_Gauge:
		header.kind = gaugeKind
		numbers = data.Gauge.GetDataPoints()
	case *metrics.Metric_Sum:
		header.kind = sumKind
		header.temporality = data.Sum.GetAggregationTemporality()
		header.monotonic = data.Sum.GetIsMonotonic()
		numbers = data.Sum.GetDataPoints()
	case *metrics.Metric_Histogram:
		header.kind = histogramKind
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
		return b.writeNumbers(ctx, &header, numbers)
	}
	return b.writeHistograms(ctx, &header, histograms)
}

func (b *exportTx) writeNumbers(ctx context.Context, metric *metricHeader, points []*metrics.NumberDataPoint) error {
	for _, point := range points {
		if err := ctx.Err(); err != nil {
			return err
		}
		start, end := point.GetStartTimeUnixNano(), point.GetTimeUnixNano()
		if metric.kind == gaugeKind {
			// The row key uses collection time alone. The point still carries its original start.
			start = 0
		}
		if end == 0 || start > end || (point.GetValue() == nil && !hasNoRecordedValue(point.GetFlags())) {
			b.counts.Invalid++
			continue
		}

		if err := b.writePoint(ctx, metric, start, point); err != nil {
			return err
		}
	}
	return nil
}

func (b *exportTx) writeHistograms(ctx context.Context, metric *metricHeader, points []*metrics.HistogramDataPoint) error {
	for _, point := range points {
		if err := ctx.Err(); err != nil {
			return err
		}
		start, end := point.GetStartTimeUnixNano(), point.GetTimeUnixNano()
		if end == 0 || start > end || (!hasNoRecordedValue(point.GetFlags()) && !isValidHistogram(point)) {
			b.counts.Invalid++
			continue
		}

		if err := b.writePoint(ctx, metric, start, point); err != nil {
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

func (b *exportTx) writePoint(ctx context.Context, metric *metricHeader, startNS uint64, point metricPoint) error {
	point = proto.CloneOf(point)
	attrs := point.GetAttributes()
	normalizePointAttributes(attrs, point.GetExemplars())

	key, err := metric.seriesKey(attrs)
	if err != nil {
		return err
	}

	if b.tx == nil {
		tx, err := b.repository.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}

		b.tx = tx
	}

	// Decimal strings preserve the full unsigned OTLP range through database/sql.
	start, end := strconv.FormatUint(startNS, 10), strconv.FormatUint(point.GetTimeUnixNano(), 10)

	var retained string
	find := b.repository.statements.MustLookup("queries/find_point.sql")
	err = b.tx.QueryRowContext(ctx, find, key, start, end).Scan(&retained)
	if errors.Is(err, sql.ErrNoRows) {
		return b.insertPoint(ctx, metric, key, start, end, point)
	}
	if err != nil {
		return err
	}

	same, err := sameStoredPoint(retained, point)
	if err != nil {
		return err
	}

	if same {
		b.counts.Replayed++
	} else {
		b.counts.Conflicting++
	}
	return nil
}

func (b *exportTx) insertPoint(ctx context.Context, metric *metricHeader, key []byte, start, end string, point proto.Message) error {
	content, err := encodeJSON(point)
	if err != nil {
		return err
	}
	insert := b.repository.statements.MustLookup("queries/insert_point.sql")
	if err := b.storeHeaders(ctx, metric); err != nil {
		return err
	}
	_, err = b.tx.ExecContext(ctx, insert, key, metric.id, start, end, b.receivedNS, content)
	if err != nil {
		return err
	}
	b.counts.Stored++
	return nil
}

func sameStoredPoint(content string, point proto.Message) (bool, error) {
	codec := proto.NewJSON()
	retained := point.ProtoReflect().New().Interface()
	if err := codec.Decode(bytes.NewBufferString(content), retained); err != nil {
		return false, err
	}
	if proto.Equal(retained, point) {
		return true, nil
	}

	// Ignore unknown wire fields, which are outside the stored ProtoJSON schema.
	var encoded bytes.Buffer
	if err := codec.Encode(&encoded, point); err != nil {
		return false, err
	}
	known := point.ProtoReflect().New().Interface()
	if err := codec.Decode(&encoded, known); err != nil {
		return false, err
	}
	return proto.Equal(retained, known), nil
}
