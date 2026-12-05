package model

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/time"
)

const millisecondsPerSecond = float64(time.Second / time.Millisecond)

func serverRequestCharts(filters Filters, protocol string, buckets []storage.RequestBucket) []Chart {
	filters.Protocol = protocol
	traffic := Chart{Label: "metrics.traffic", Unit: "metrics.requests_per_second"}
	status := Chart{Label: "metrics.non_success", Unit: "metrics.requests_per_second", Series: []string{"metrics.grpc_non_ok"}}
	if protocol == "http" {
		status.Series = []string{"metrics.http_4xx", "metrics.http_5xx"}
	}
	return []Chart{
		trafficChart(filters, traffic, buckets),
		latencyChart(filters, buckets, millisecondsPerSecond),
		buildChart(filters, status, len(buckets), statusMeasurements(protocol, buckets)),
		spreadChart(filters, buckets),
	}
}

func outboundRequestCharts(filters Filters, unit string, buckets []storage.RequestBucket) []Chart {
	traffic := Chart{Label: "metrics.outbound_traffic", Unit: unit}
	errors := Chart{Label: "metrics.outbound_errors", Unit: unit}
	return []Chart{
		trafficChart(filters, traffic, buckets),
		latencyChart(filters, buckets, millisecondsPerSecond),
		errorChart(filters, errors, buckets),
		spreadChart(filters, buckets),
	}
}

func trafficChart(filters Filters, chart Chart, buckets []storage.RequestBucket) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Traffic
		return bucket, []Value{chartValue(bucket.DoubleValue)}
	})
}

func latencyChart(filters Filters, buckets []storage.RequestBucket, milliseconds float64) Chart {
	chart := Chart{Label: "metrics.latency", Unit: "metrics.ms", Series: []string{"metrics.p50", "metrics.p95", "metrics.p99"}}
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

func errorChart(filters Filters, chart Chart, buckets []storage.RequestBucket) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket, value := errorReading(&buckets[i])
		return bucket, []Value{chartValue(value)}
	})
}

func spreadChart(filters Filters, buckets []storage.RequestBucket) Chart {
	chart := Chart{Label: "metrics.spread", Unit: "metrics.ratio"}
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Latency
		var value *float64
		if p := bucket.Percentiles; p != nil {
			if p.P50 != nil && p.P99 != nil && *p.P50 > 0 {
				value = scale(p.P99, 1 / *p.P50)
			} else {
				bucket.Coverage = storage.Unavailable
			}
		}
		return bucket, []Value{chartValue(value)}
	})
}

func statusMeasurements(protocol string, buckets []storage.RequestBucket) func(int) (storage.MetricBucket, []Value) {
	return func(i int) (storage.MetricBucket, []Value) {
		request := &buckets[i]
		bucket, errors := errorReading(request)
		if protocol == "http" {
			var client *float64
			if errors != nil {
				client = &request.ClientErrors
			}
			return bucket, []Value{chartValue(client), chartValue(errors)}
		}
		return bucket, []Value{chartValue(errors)}
	}
}

func errorReading(request *storage.RequestBucket) (storage.MetricBucket, *float64) {
	bucket := request.Traffic
	bucket.Coverage = request.StatusCoverage
	if bucket.Coverage == storage.Observed || bucket.Coverage == storage.Partial {
		return bucket, &request.Errors
	}
	return bucket, nil
}
