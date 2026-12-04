package model

import (
	"math"
	"strconv"

	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
)

const (
	millisecondsPerSecond = float64(time.Second / time.Millisecond)
	bytesPerMebibyte      = 1024 * 1024
	percentScale          = 100
)

// Chart presents one metric panel, with a shared time axis across all panels.
type Chart struct {
	// Current is the final bucket in the selected interval when the chart contains any readings.
	Current *Bucket
	// Label identifies the localized panel heading.
	Label string
	// Unit identifies the localized display unit.
	Unit string
	// Series identifies the localized value labels in each bucket.
	Series []string
	// Buckets contains time-ordered values and coverage.
	Buckets []Bucket
}

// Bucket is one group of chart readings on the shared axis.
type Bucket struct {
	// Start is the inclusive displayed time in UTC.
	Start time.Time
	// End is the exclusive displayed time in UTC.
	End time.Time
	// URL narrows Metrics to this bucket when no instance filter is needed.
	URL string
	// Coverage identifies the localized coverage message, if any.
	Coverage string
	// Values contains available measurements in the chart's series order.
	Values []Value
}

// Value carries the precise display text and its height on a shared chart scale.
type Value struct {
	// Label identifies the localized measurement name, if applicable.
	Label string
	// Text is the display value. An empty value means unavailable.
	Text string
	// Coverage identifies a localized status for an individual runtime series.
	Coverage string
	// Height is the proportion of the chart's vertical scale, as a percentage.
	Height float64
}

func requestCharts(filters Filters, protocol string, buckets []storage.RequestBucket) []Chart {
	filters.Protocol = protocol
	traffic := Chart{Label: "metrics.traffic", Unit: "metrics.requests_per_second"}
	status := Chart{Label: "metrics.non_success", Unit: "metrics.requests_per_second", Series: []string{"metrics.grpc_non_ok"}}
	if protocol == "http" {
		status.Series = []string{"metrics.http_4xx", "metrics.http_5xx"}
	}
	spread := Chart{Label: "metrics.spread", Unit: "metrics.ratio"}

	return []Chart{
		trafficChart(filters, traffic, buckets),
		latencyChart(filters, buckets, millisecondsPerSecond),
		buildChart(filters, status, len(buckets), statusMeasurements(protocol, buckets)),
		buildChart(filters, spread, len(buckets), spreadMeasurements(buckets)),
	}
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

func trafficChart(filters Filters, chart Chart, buckets []storage.RequestBucket) Chart {
	return buildChart(filters, chart, len(buckets), func(i int) (storage.MetricBucket, []Value) {
		bucket := buckets[i].Traffic
		return bucket, []Value{chartValue(bucket.DoubleValue)}
	})
}

func spreadMeasurements(buckets []storage.RequestBucket) func(int) (storage.MetricBucket, []Value) {
	return func(i int) (storage.MetricBucket, []Value) {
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
	}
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

func buildChart(filters Filters, chart Chart, count int, measure func(int) (storage.MetricBucket, []Value)) Chart {
	chart.Buckets = make([]Bucket, count)

	var top float64
	var hasReadings bool
	for i := range chart.Buckets {
		bucket, values := measure(i)
		for j := range values {
			if len(chart.Series) > 0 {
				values[j].Label = chart.Series[j]
			}
			top = max(top, values[j].Height)
		}
		chart.Buckets[i] = Bucket{
			Start: bucket.StartTime, End: bucket.EndTime, Coverage: coverageLabel(bucket.Coverage), Values: values,
		}
		if strings.IsEmpty(filters.Instance) {
			chart.Buckets[i].URL = filters.rangeURL(bucket.StartTime, bucket.EndTime)
		}
		if bucket.Coverage != storage.NoData {
			hasReadings = true
		}
	}
	if hasReadings {
		chart.Current = &chart.Buckets[count-1]
	}
	if top > 0 {
		chart.setHeights(top)
	}
	return chart
}

func chartValue(reading *float64) Value {
	if reading == nil || math.IsNaN(*reading) || math.IsInf(*reading, 0) {
		return Value{}
	}
	return Value{Text: strconv.FormatFloat(*reading, 'g', 4, 64), Height: *reading}
}

func (chart *Chart) setHeights(top float64) {
	for _, bucket := range chart.Buckets {
		for i := range bucket.Values {
			bucket.Values[i].Height = percentScale * (bucket.Values[i].Height / top)
		}
	}
}

func scale(value *float64, factor float64) *float64 {
	if value == nil {
		return nil
	}

	scaled := *value * factor
	return &scaled
}

func coverageLabel(coverage storage.Coverage) string {
	switch coverage {
	case storage.NoData:
		return "metrics.no_samples"
	case storage.Stale:
		return "metrics.stale"
	case storage.Partial:
		return "metrics.partial"
	case storage.Unavailable:
		return "metrics.unavailable_value"
	case storage.Observed:
		return strings.Empty
	}
	return strings.Empty
}
