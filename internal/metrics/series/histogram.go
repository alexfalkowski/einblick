package series

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/slices"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

const (
	median       = 0.50
	percentile95 = 0.95
	percentile99 = 0.99
)

// A delta histogram reports its distribution even when the interval duration is unknown.
func (p *Point) hasUsableDistribution(previous *Point, cutoff uint64) bool {
	delta := p.Temporality == metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA
	if delta && p.StartNS == 0 {
		return p.Recorded()
	}
	_, valid := p.ElapsedNS(previous, cutoff)
	return valid
}

func (t *bucketTotals) addHistogram(point, previous *Point) bool {
	histogram := point.Histogram
	bounds, counts := histogram.GetExplicitBounds(), histogram.GetBucketCounts()
	var prior []uint64
	if point.SameCumulativeStart(previous) {
		if !canSubtractHistogram(histogram, previous.Histogram) {
			return false
		}
		if histogram.GetCount() == previous.Histogram.GetCount() {
			return true
		}
		prior = previous.Histogram.GetBucketCounts()
	} else if histogram.GetCount() == 0 {
		return true
	}
	if len(counts) == 0 {
		return false
	}
	return t.mergeHistogram(bounds, counts, prior)
}

func (t *bucketTotals) mergeHistogram(bounds []float64, counts, prior []uint64) bool {
	if t.counts == nil {
		t.bounds = bounds
		t.counts = make([]float64, len(counts))
	}
	if !slices.Equal(t.bounds, bounds) {
		t.incompatible = true
		return false
	}
	for i, count := range counts {
		if prior != nil {
			count -= prior[i]
		}
		t.counts[i] += float64(count)
	}
	return true
}

func (t *bucketTotals) percentiles() (*storage.HistogramPercentiles, storage.Coverage) {
	if t.incompatible {
		return nil, storage.Unavailable
	}
	var count float64
	for _, bucket := range t.counts {
		count += bucket
	}
	if count == 0 {
		return nil, storage.NoData
	}
	percentiles := &storage.HistogramPercentiles{
		P50: t.quantile(count * median),
		P95: t.quantile(count * percentile95),
		P99: t.quantile(count * percentile99),
	}
	if percentiles.IsEmpty() {
		return nil, storage.Unavailable
	}
	missingTail := percentiles.P95 == nil || percentiles.P99 == nil
	if percentiles.P50 == nil || missingTail {
		return percentiles, storage.Partial
	}
	return percentiles, storage.Observed
}

func (t *bucketTotals) quantile(rank float64) *float64 {
	var lower, before float64
	for i, upper := range t.bounds {
		count := t.counts[i]
		if count > 0 && before+count >= rank {
			unknownLowerBound := !t.nonnegative || upper < 0
			if i == 0 && unknownLowerBound {
				return nil // Only known duration instruments have a zero lower bound.
			}

			fraction := (rank - before) / count

			var value float64
			if lower < 0 && upper > 0 {
				value = lower*(1-fraction) + upper*fraction
			} else {
				value = lower + (upper-lower)*fraction
			}
			return &value
		}
		before += count
		lower = upper
	}
	return nil // The last bucket has no finite upper bound.
}

func canSubtractHistogram(current, previous *metrics.HistogramDataPoint) bool {
	counts, prior := current.GetBucketCounts(), previous.GetBucketCounts()
	bounds, priorBounds := current.GetExplicitBounds(), previous.GetExplicitBounds()
	if len(counts) != len(prior) || !slices.Equal(bounds, priorBounds) {
		return false
	}
	for i, count := range counts {
		if count < prior[i] {
			return false
		}
	}
	return true
}
