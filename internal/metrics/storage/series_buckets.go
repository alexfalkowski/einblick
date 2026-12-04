package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// Coverage describes how much observed data contributes a usable value.
type Coverage int

// NoData means the bucket contains no observations.
const NoData Coverage = 0

// Observed means the bucket has a usable value with no known omissions.
const Observed Coverage = 1

// Partial means the bucket has a usable value with known omissions.
const Partial Coverage = 2

// Unavailable means observations could not produce a usable value.
const Unavailable Coverage = 3

// Stale means that the observations explicitly marked the value as missing.
const Stale Coverage = 4

func (c Coverage) hasValue() bool {
	return c == Observed || c == Partial
}

// Merge combines coverage within a bucket. A partial result requires at least one usable reading.
func (c Coverage) Merge(other Coverage) Coverage {
	switch {
	case c == NoData:
		return other
	case other == NoData || c == other:
		return c
	case c.hasValue() || other.hasValue():
		return Partial
	default:
		return Unavailable
	}
}

// markGap records time omitted between delta intervals or across a cumulative reset.
func (p *storedPoint) markGap(previous *storedPoint, calculation Calculation, periods []query.ActivityBucket, totals []bucketTotals) {
	if calculation == LastValue {
		return
	}
	if !previous.recorded() || !p.recorded() {
		return
	}
	if p.startNS <= previous.endNS || p.startNS >= p.endNS {
		return
	}

	// The previous collection time is in its assigned bucket, or before the requested range.
	gapEnd := query.Timestamp(p.startNS)
	for i := max(previous.bucket, 0); i <= p.bucket && periods[i].StartTime.Before(gapEnd); i++ {
		totals[i].hasGap = true
	}
}

// seriesBucket accumulates one metric series within one time bucket.
type seriesBucket struct {
	// latestInt preserves an exact integer reading.
	latestInt *int64

	// latestDouble preserves a floating-point reading.
	latestDouble *float64

	// index selects the active UTC bucket in the overall query.
	index int

	// value is the latest reading or the total increase across usable intervals.
	value float64

	// duration is the number of seconds covered by usable rate intervals.
	duration float64

	// coverage describes this series's contribution to the bucket.
	coverage Coverage
}

func (s *seriesBucket) addPoint(point, previous *storedPoint, cutoff uint64, calculation Calculation, totals []bucketTotals) {
	if point.bucket < 0 {
		return
	}
	if previous == nil || previous.bucket != point.bucket {
		totals[point.bucket].reportingSeries++
	}
	if point.bucket != s.index {
		s.addTo(&totals[s.index], calculation)
		*s = seriesBucket{index: point.bucket}
	}

	switch {
	case calculation == LastValue:
		s.setLatest(point)
	case point.stale():
		s.coverage = s.coverage.Merge(Stale)
	default:
		s.addInterval(calculation, point, previous, cutoff, &totals[s.index])
	}
}

func (s *seriesBucket) setLatest(point *storedPoint) {
	s.latestInt, s.latestDouble = nil, nil
	switch value := point.number.GetValue().(type) {
	case *metrics.NumberDataPoint_AsInt:
		s.latestInt = &value.AsInt
	case *metrics.NumberDataPoint_AsDouble:
		s.latestDouble = &value.AsDouble
	}

	s.value, _ = numericValue(point.number)

	switch {
	case point.stale():
		s.coverage = Stale
	case point.number.GetValue() != nil && point.recorded():
		s.coverage = Observed
	default:
		s.coverage = Unavailable
	}
}

func (s *seriesBucket) addInterval(calculation Calculation, point, previous *storedPoint, cutoff uint64, total *bucketTotals) {
	if calculation == Percentiles {
		if !point.hasUsableDistribution(previous, cutoff) || !total.addHistogram(point, previous) {
			s.coverage = s.coverage.Merge(Unavailable)
		}
		return
	}

	duration, valid := point.elapsedNS(previous, cutoff)
	if !valid {
		s.coverage = s.coverage.Merge(Unavailable)
		return
	}

	count, valid := point.count(previous)
	if !valid {
		s.coverage = s.coverage.Merge(Unavailable)
		return
	}

	s.value += count
	s.duration += seconds(duration)
	s.coverage = s.coverage.Merge(Observed)
}

// addTo combines series only after using each series's own elapsed time.
func (s *seriesBucket) addTo(total *bucketTotals, calculation Calculation) {
	total.coverage = total.coverage.Merge(s.coverage)
	if !s.coverage.hasValue() {
		return
	}

	if calculation == LastValue {
		total.latestInt, total.latestDouble = s.latestInt, s.latestDouble
		total.value += s.value
	} else {
		total.value += s.value / s.duration
	}
}

type bucketTotals struct {
	// latestInt preserves the original integer for a per-series result.
	latestInt *int64

	// latestDouble preserves the original double for a per-series result.
	latestDouble *float64

	// bounds contains the explicit histogram boundaries shared by merged intervals.
	bounds []float64

	// counts sums interval observations for each histogram bucket.
	counts []float64

	// reportingSeries counts distinct series with a point in this bucket.
	reportingSeries int

	// value sums the last readings or the per-second rates across series.
	value float64

	// coverage describes contributions before estimating any histogram percentiles.
	coverage Coverage

	// nonnegative gives duration quantiles a zero lower bound for the first bucket.
	nonnegative bool

	// incompatible marks differing histogram layouts that invalidate the distribution.
	incompatible bool

	// hasGap marks an uncovered interval that overlaps this bucket.
	hasGap bool
}

func (t *bucketTotals) bucket(calculation Calculation, period query.ActivityBucket, combine bool) MetricBucket {
	bucket := MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, Coverage: t.coverage}
	switch {
	case calculation == Percentiles:
		percentiles, coverage := t.percentiles()
		bucket.Percentiles = percentiles
		bucket.Coverage = bucket.Coverage.Merge(coverage)
	case calculation == LastValue && !combine:
		if t.coverage.hasValue() {
			bucket.IntValue, bucket.DoubleValue = t.latestInt, t.latestDouble
		}
	case t.coverage.hasValue():
		value := t.value
		bucket.DoubleValue = &value
	}
	if t.hasGap && bucket.Coverage == Observed {
		bucket.Coverage = Partial
	}
	return bucket
}
