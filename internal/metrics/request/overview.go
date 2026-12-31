package request

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
)

// Outcome classifies all observations from one request or operation stream.
type Outcome int

// Unknown means the instrument did not supply a usable outcome.
const Unknown Outcome = 0

// Success includes Redis misses and HTTP responses below 400.
const Success Outcome = 1

// ClientError keeps inbound HTTP 4xx separate from server failures.
const ClientError Outcome = 2

// Failure includes outbound HTTP 4xx and recorded transport failures.
const Failure Outcome = 3

// NewOverview combines one instrument across workers.
func NewOverview(window *series.Window) *Overview {
	return &Overview{
		traffic: series.NewAggregation(window, storage.Rate), latency: series.NewDurationAggregation(window),
		buckets: make([]bucketTotals, len(window.Periods())),
	}
}

// Overview pools latency histograms and sums rates calculated per stream.
type Overview struct {
	traffic *series.Aggregation
	latency *series.Aggregation
	buckets []bucketTotals
}

// StartStream expects readings from firstBucket through lastBucket, inclusive.
func (o *Overview) StartStream(firstBucket, lastBucket int, outcome Outcome) Stream {
	o.buckets[firstBucket].streamDelta++
	if lastBucket+1 < len(o.buckets) {
		o.buckets[lastBucket+1].streamDelta--
	}
	return Stream{overview: o, outcome: outcome}
}

// Buckets returns the aligned readings after all streams have finished.
func (o *Overview) Buckets() []storage.RequestBucket {
	buckets := make([]storage.RequestBucket, len(o.buckets))
	var expected int
	for i, totals := range o.buckets {
		expected += totals.streamDelta
		traffic := o.traffic.CombinedBucket(i, expected)
		buckets[i] = storage.RequestBucket{
			Traffic: traffic, Latency: o.latency.CombinedBucket(i, expected),
			ClientErrors: totals.clientErrorRate, Errors: totals.failureRate,
			StatusCoverage: totals.statusCoverage(traffic),
		}
	}
	return buckets
}

// Apply stores the combined request readings under the matching dashboard instrument.
func (o *Overview) Apply(s *storage.ServiceMetrics, name string) {
	buckets := o.Buckets()
	switch name {
	case storage.HTTPServerRequestDurationName:
		s.HTTP = buckets
	case storage.RPCServerCallDurationName:
		s.GRPC = buckets
	case storage.HTTPClientRequestDurationName:
		s.HTTPClient = buckets
	case storage.RPCClientCallDurationName:
		s.GRPCClient = buckets
	case storage.DBClientOperationDurationName:
		s.SQL.Operations = buckets
	case storage.RedisConnectionsUseTimeName:
		s.Redis.Operations = buckets
	}
}

type bucketTotals struct {
	unknownRate     float64
	successRate     float64
	clientErrorRate float64
	failureRate     float64
	streamDelta     int
}

func (b *bucketTotals) addRate(outcome Outcome, rate float64) {
	switch outcome {
	case Unknown:
		b.unknownRate += rate
	case Success:
		b.successRate += rate
	case ClientError:
		b.clientErrorRate += rate
	case Failure:
		b.failureRate += rate
	}
}

func (b *bucketTotals) statusCoverage(traffic storage.MetricBucket) storage.Coverage {
	if traffic.DoubleValue == nil || b.unknownRate == 0 {
		return traffic.Coverage
	}
	if b.successRate+b.clientErrorRate+b.failureRate > 0 {
		return storage.Partial
	}
	return storage.Unavailable
}
