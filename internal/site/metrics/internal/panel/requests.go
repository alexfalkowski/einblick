package panel

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/site/metrics/internal/filter"
	"github.com/alexfalkowski/go-service/v4/time"
)

const millisecondsPerSecond = float64(time.Second / time.Millisecond)

func serverRequestCharts(filters filter.Selection, protocol string, readings *storage.ServiceMetrics) []Chart {
	filters.Protocol = protocol
	failureVolume := Chart{Label: "metrics.non_success", Unit: "metrics.calls_per_minute", Series: []string{"metrics.grpc_non_ok"}}
	if protocol == "http" {
		failureVolume.Unit = "metrics.requests_per_minute"
		failureVolume.Series = []string{"metrics.http_4xx", "metrics.http_5xx"}
		failureVolume.Primary = 1
	}
	charts := newRequestCharts("metrics.traffic", failureVolume)
	if readings == nil {
		empty := charts.panelCharts()
		for i := range empty {
			empty[i].Start, empty[i].End = filters.StartTime, filters.EndTime
		}
		return empty
	}
	var buckets []storage.RequestBucket
	if protocol == "http" {
		buckets = readings.HTTP
	} else {
		buckets = readings.GRPC
	}
	return charts.withBuckets(filters, buckets, millisecondsPerSecond)
}

func outboundRequestCharts(filters filter.Selection, unit string, buckets []storage.RequestBucket) []Chart {
	failureVolume := Chart{Label: "metrics.outbound_errors", Unit: unit}
	return newRequestCharts("metrics.outbound_traffic", failureVolume).withBuckets(filters, buckets, millisecondsPerSecond)
}

func newRequestCharts(rateLabel string, failureVolume Chart) requestCharts {
	errorShare := Chart{Label: "metrics.error_share", Unit: "metrics.percent", Series: failureVolume.Series, Primary: failureVolume.Primary}
	latency := Chart{Label: "metrics.latency", Unit: "metrics.ms", Series: []string{"metrics.p50", "metrics.p95", "metrics.p99"}, Primary: 1}
	return requestCharts{
		traffic: Chart{Label: rateLabel, Unit: failureVolume.Unit}, errorShare: errorShare, latency: latency, failureVolume: failureVolume,
	}
}

type requestCharts struct {
	traffic, errorShare, latency, failureVolume Chart
}

func (r requestCharts) withBuckets(filters filter.Selection, buckets []storage.RequestBucket, milliseconds float64) []Chart {
	r.traffic = trafficChart(filters, r.traffic, buckets)
	r.errorShare = buildChart(filters, r.errorShare, len(buckets), errorPercentages(r.errorShare, buckets))
	r.latency = latencyChart(filters, r.latency, buckets, milliseconds)
	r.failureVolume = buildChart(filters, r.failureVolume, len(buckets), failureRates(r.failureVolume, buckets))
	for i := range buckets {
		request := &buckets[i]
		if request.StatusCoverage != storage.Observed || request.Traffic.DoubleValue == nil || *request.Traffic.DoubleValue != 0 {
			continue
		}
		r.errorShare.Buckets[i].Coverage = "metrics.no_requests"
		r.latency.Buckets[i].Coverage = "metrics.no_requests"
	}
	return r.panelCharts()
}

func (r requestCharts) panelCharts() []Chart {
	return []Chart{r.traffic, r.errorShare, r.latency, r.failureVolume}
}

func trafficChart(filters filter.Selection, chart Chart, buckets []storage.RequestBucket) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Traffic
		return bucket, []Value{chartValue(bucket.DoubleValue)}
	})
}

func latencyChart(filters filter.Selection, chart Chart, buckets []storage.RequestBucket, milliseconds float64) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Latency
		if bucket.Percentiles == nil {
			return bucket, []Value{{}, {}, {}}
		}
		p := bucket.Percentiles
		return bucket, []Value{
			chartValue(scale(p.P50, milliseconds)), chartValue(scale(p.P95, milliseconds)),
			chartValue(scale(p.P99, milliseconds)),
		}
	})
}

func errorPercentages(chart Chart, buckets []storage.RequestBucket) func(int) (storage.MetricBucket, []Value) {
	return func(i int) (storage.MetricBucket, []Value) {
		request := &buckets[i]
		bucket := request.Traffic
		bucket.Coverage = request.StatusCoverage
		if bucket.Coverage == storage.Observed && bucket.DoubleValue != nil && *bucket.DoubleValue > 0 {
			return bucket, outcomeValues(chart, request, percentScale / *bucket.DoubleValue)
		}
		if bucket.Coverage == storage.Observed {
			bucket.Coverage = storage.Unavailable
		}
		return bucket, make([]Value, max(1, len(chart.Series)))
	}
}

func failureRates(chart Chart, buckets []storage.RequestBucket) func(int) (storage.MetricBucket, []Value) {
	return func(i int) (storage.MetricBucket, []Value) {
		request := &buckets[i]
		bucket := request.Traffic
		bucket.Coverage = request.StatusCoverage
		if bucket.Coverage == storage.Observed || bucket.Coverage == storage.Partial {
			return bucket, outcomeValues(chart, request, 1)
		}
		return bucket, make([]Value, max(1, len(chart.Series)))
	}
}

func outcomeValues(chart Chart, request *storage.RequestBucket, multiplier float64) []Value {
	failed := chartValue(scale(&request.Errors, multiplier))
	if len(chart.Series) > 1 {
		return []Value{chartValue(scale(&request.ClientErrors, multiplier)), failed}
	}
	return []Value{failed}
}
