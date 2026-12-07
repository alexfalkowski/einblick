package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/time"
)

const millisecondsPerSecond = float64(time.Second / time.Millisecond)

func serverRequestCharts(filters Filters, protocol string, buckets []storage.RequestBucket) []Chart {
	filters.Protocol = protocol
	failureVolume := Chart{Label: "metrics.non_success", Unit: "metrics.calls_per_second", Series: []string{"metrics.grpc_non_ok"}}
	if protocol == "http" {
		failureVolume.Unit = "metrics.requests_per_second"
		failureVolume.Series = []string{"metrics.http_4xx", "metrics.http_5xx"}
		failureVolume.Primary = 1
	}
	return requestCharts(filters, "metrics.traffic", failureVolume, buckets, millisecondsPerSecond)
}

func outboundRequestCharts(filters Filters, unit string, buckets []storage.RequestBucket) []Chart {
	failureVolume := Chart{Label: "metrics.outbound_errors", Unit: unit}
	return requestCharts(filters, "metrics.outbound_traffic", failureVolume, buckets, millisecondsPerSecond)
}

func requestCharts(filters Filters, rateLabel string, failureVolume Chart, buckets []storage.RequestBucket, milliseconds float64) []Chart {
	traffic := Chart{Label: rateLabel, Unit: failureVolume.Unit}
	errorShare := Chart{
		Label: "metrics.error_share", Unit: "metrics.percent", Series: failureVolume.Series, Primary: failureVolume.Primary,
	}
	return []Chart{
		trafficChart(filters, traffic, buckets),
		buildChart(filters, errorShare, len(buckets), errorPercentages(errorShare, buckets)),
		latencyChart(filters, buckets, milliseconds),
		buildChart(filters, failureVolume, len(buckets), failureRates(failureVolume, buckets)),
	}
}

func trafficChart(filters Filters, chart Chart, buckets []storage.RequestBucket) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Traffic
		return bucket, []Value{chartValue(bucket.DoubleValue)}
	})
}

func latencyChart(filters Filters, buckets []storage.RequestBucket, milliseconds float64) Chart {
	chart := Chart{
		Label: "metrics.latency", Unit: "metrics.ms", Series: []string{"metrics.p50", "metrics.p95", "metrics.p99"}, Primary: 1,
	}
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
