package metrics

import (
	v1 "github.com/alexfalkowski/einblick/v2/api/einblick/v1"
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/meta"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var metricKinds = map[string]v1.MetricKind{
	"gauge":     v1.MetricKind_METRIC_KIND_GAUGE,
	"sum":       v1.MetricKind_METRIC_KIND_SUM,
	"histogram": v1.MetricKind_METRIC_KIND_HISTOGRAM,
}

var storageKinds = map[v1.MetricKind]string{
	v1.MetricKind_METRIC_KIND_GAUGE:     "gauge",
	v1.MetricKind_METRIC_KIND_SUM:       "sum",
	v1.MetricKind_METRIC_KIND_HISTOGRAM: "histogram",
}

var calculations = map[v1.MetricCalculation]storage.Calculation{
	v1.MetricCalculation_METRIC_CALCULATION_LAST_VALUE:  storage.LastValue,
	v1.MetricCalculation_METRIC_CALCULATION_RATE:        storage.Rate,
	v1.MetricCalculation_METRIC_CALCULATION_PERCENTILES: storage.Percentiles,
}

var groupings = map[v1.MetricGrouping]bool{
	v1.MetricGrouping_METRIC_GROUPING_UNSPECIFIED: false,
	v1.MetricGrouping_METRIC_GROUPING_PER_SERIES:  false,
	v1.MetricGrouping_METRIC_GROUPING_COMBINED:    true,
}

var coverage = map[storage.Coverage]v1.MetricBucket_Coverage{
	storage.NoData:      v1.MetricBucket_COVERAGE_NO_DATA,
	storage.Observed:    v1.MetricBucket_COVERAGE_OBSERVED,
	storage.Partial:     v1.MetricBucket_COVERAGE_PARTIAL,
	storage.Unavailable: v1.MetricBucket_COVERAGE_UNAVAILABLE,
	storage.Stale:       v1.MetricBucket_COVERAGE_STALE,
}

// NewService returns the versioned adapter for the metric repository.
func NewService(repo storage.Repository) *Service {
	return &Service{repo: repo}
}

// Service adapts instrument discovery and series reads for both query transports.
type Service struct {
	// repo discovers retained instruments and calculates their time series.
	repo storage.Repository
}

// ListMetrics discovers instruments with retained observations.
func (s *Service) ListMetrics(ctx context.Context, req *v1.ListMetricsRequest) (*v1.ListMetricsResponse, error) {
	instruments, err := s.repo.List(ctx, storage.ListQuery{
		Service: req.Service, ServiceInstanceID: req.ServiceInstanceId,
		PageSize: int(req.GetPageSize()), PageToken: req.GetPageToken(),
	})
	if err != nil {
		return nil, err
	}

	response := &v1.ListMetricsResponse{
		Meta: meta.Strings(ctx), Metrics: make([]*v1.Metric, len(instruments.Metrics)), NextPageToken: instruments.NextPageToken,
	}
	for i, instrument := range instruments.Metrics {
		response.Metrics[i] = &v1.Metric{
			Service: instrument.Service, ScopeName: instrument.ScopeName, ScopeVersion: instrument.ScopeVersion,
			Name: instrument.Name, Unit: instrument.Unit, Kind: metricKinds[instrument.Kind],
			AggregationTemporality: instrument.Temporality, IsMonotonic: instrument.Monotonic,
		}
	}
	return response, nil
}

// QueryMetrics reads a native instrument over the requested time range.
func (s *Service) QueryMetrics(ctx context.Context, req *v1.QueryMetricsRequest) (*v1.QueryMetricsResponse, error) {
	if err := req.GetStartTime().CheckValid(); err != nil {
		return nil, errors.Join(query.ErrInvalidQuery, err)
	}

	if err := req.GetEndTime().CheckValid(); err != nil {
		return nil, errors.Join(query.ErrInvalidQuery, err)
	}

	combine, known := groupings[req.GetGrouping()]
	if !known {
		return nil, query.ErrInvalidQuery
	}

	start := req.GetStartTime().AsTime()
	instrument := req.GetMetric()

	result, err := s.repo.Query(ctx, storage.MetricQuery{
		StartTime: start, EndTime: req.GetEndTime().AsTime(),
		ServiceInstanceID: req.ServiceInstanceId, PageSize: int(req.GetPageSize()), PageToken: req.GetPageToken(),
		Calculation: calculations[req.GetCalculation()], Combine: combine,
		Metric: storage.Metric{
			Service: instrument.GetService(), ScopeName: instrument.GetScopeName(), ScopeVersion: instrument.GetScopeVersion(),
			Name: instrument.GetName(), Unit: instrument.GetUnit(), Kind: storageKinds[instrument.GetKind()],
			Temporality: instrument.GetAggregationTemporality(), Monotonic: instrument.GetIsMonotonic(),
		},
	})
	if err != nil {
		return nil, err
	}

	response := &v1.QueryMetricsResponse{
		Meta:          meta.Strings(ctx),
		TimeSeries:    make([]*v1.MetricTimeSeries, len(result.Series)),
		Unit:          result.Unit,
		NextPageToken: result.NextPageToken,
	}
	if result.RetentionStart.After(start) {
		response.EffectiveStartTime = timestamppb.New(result.RetentionStart)
	}
	for i := range result.Series {
		series, err := timeSeries(&result.Series[i])
		if err != nil {
			return nil, err
		}
		response.TimeSeries[i] = series
	}
	return response, nil
}

func timeSeries(series *storage.TimeSeries) (*v1.MetricTimeSeries, error) {
	result := &v1.MetricTimeSeries{Attributes: series.Attributes, Buckets: make([]*v1.MetricBucket, len(series.Buckets))}
	if len(series.Resource) != 0 {
		result.Resource = &metrics.ResourceMetrics{}
		if err := proto.NewJSON().Decode(bytes.NewReader(series.Resource), result.GetResource()); err != nil {
			return nil, err
		}
	}
	if len(series.Scope) != 0 {
		result.Scope = &metrics.ScopeMetrics{}
		if err := proto.NewJSON().Decode(bytes.NewReader(series.Scope), result.GetScope()); err != nil {
			return nil, err
		}
	}
	for i, bucket := range series.Buckets {
		result.Buckets[i] = metricBucket(bucket)
	}
	return result, nil
}

func metricBucket(bucket storage.MetricBucket) *v1.MetricBucket {
	value := &v1.MetricBucket{
		StartTime: timestamppb.New(bucket.StartTime), EndTime: timestamppb.New(bucket.EndTime), Coverage: coverage[bucket.Coverage],
	}
	switch {
	case bucket.IntValue != nil:
		value.Measurement = &v1.MetricBucket_IntValue{IntValue: *bucket.IntValue}
	case bucket.DoubleValue != nil:
		value.Measurement = &v1.MetricBucket_DoubleValue{DoubleValue: *bucket.DoubleValue}
	case bucket.Percentiles != nil:
		p := bucket.Percentiles
		value.Measurement = &v1.MetricBucket_Percentiles{Percentiles: &v1.MetricPercentiles{P50: p.P50, P95: p.P95, P99: p.P99}}
	}
	return value
}
