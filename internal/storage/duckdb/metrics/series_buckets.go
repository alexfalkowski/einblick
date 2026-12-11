package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// bucketAggregation combines one calculation across series in the same time window.
type bucketAggregation struct {
	calculation storage.Calculation
	periods     []query.ActivityBucket
	totals      []bucketTotals
	cutoffNS    uint64
	// requireCounterBaseline excludes the first absolute host reading of each sequence.
	requireCounterBaseline bool
}

func newBucketAggregation(w *pointWindow, calculation storage.Calculation) *bucketAggregation {
	periods := w.activity.Buckets
	return &bucketAggregation{
		calculation: calculation, periods: periods, totals: make([]bucketTotals, len(periods)),
		cutoffNS: query.UnixNanoseconds(w.cutoff).Uint64(),
	}
}

func (a *bucketAggregation) buckets(combine bool, seriesCount int) []storage.MetricBucket {
	buckets := make([]storage.MetricBucket, len(a.periods))
	for i, period := range a.periods {
		total := &a.totals[i]
		bucket := total.bucket(a.calculation, period, combine)
		if combine && bucket.Coverage == storage.Observed && total.reportingSeries < seriesCount {
			bucket.Coverage = storage.Partial
		}
		buckets[i] = bucket
	}
	return buckets
}

// markGap records time omitted between delta intervals or across a cumulative reset.
func (a *bucketAggregation) markGap(p, previous *storedPoint) {
	if a.calculation == storage.LastValue {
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
	for i := max(previous.bucket, 0); i <= p.bucket && a.periods[i].StartTime.Before(gapEnd); i++ {
		a.totals[i].hasGap = true
	}
}

// seriesBucket accumulates one metric series within one time bucket.
type seriesBucket struct {
	latestInt    *int64
	latestDouble *float64

	// index selects the active UTC bucket in the overall query.
	index int

	// value is the latest reading or the total increase across usable intervals.
	value float64

	// duration is the number of seconds covered by usable rate intervals.
	duration float64

	coverage storage.Coverage
}

func (s *seriesBucket) addPoint(point, previous *storedPoint, a *bucketAggregation) {
	a.markGap(point, previous)
	if point.bucket < 0 {
		return
	}
	if previous == nil || previous.bucket != point.bucket {
		a.totals[point.bucket].reportingSeries++
	}
	if point.bucket != s.index {
		s.addTo(a)
		*s = seriesBucket{index: point.bucket}
	}

	switch {
	case a.calculation == storage.LastValue:
		s.setLatest(point)
	case point.stale():
		s.coverage = s.coverage.Merge(storage.Stale)
	default:
		s.addInterval(point, previous, a)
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
		s.coverage = storage.Stale
	case point.number.GetValue() != nil && point.recorded():
		s.coverage = storage.Observed
	default:
		s.coverage = storage.Unavailable
	}
}

func (s *seriesBucket) addInterval(point, previous *storedPoint, a *bucketAggregation) {
	if a.calculation == storage.Percentiles {
		total := &a.totals[s.index]
		if !point.hasUsableDistribution(previous, a.cutoffNS) || !total.addHistogram(point, previous) {
			s.coverage = s.coverage.Merge(storage.Unavailable)
		}
		return
	}

	duration, valid := point.elapsedNS(previous, a.cutoffNS)
	if !valid || (a.requireCounterBaseline && !point.hasCounterBaseline(previous)) {
		s.coverage = s.coverage.Merge(storage.Unavailable)
		return
	}

	count, valid := point.count(previous)
	if !valid {
		s.coverage = s.coverage.Merge(storage.Unavailable)
		return
	}

	s.value += count
	s.duration += seconds(duration)
	s.coverage = s.coverage.Merge(storage.Observed)
}

// addTo combines series only after using each series's own elapsed time.
func (s *seriesBucket) addTo(a *bucketAggregation) {
	total := &a.totals[s.index]
	total.coverage = total.coverage.Merge(s.coverage)
	if !s.coverage.HasValue() {
		return
	}

	if a.calculation == storage.LastValue {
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
	coverage storage.Coverage

	// nonnegative gives duration quantiles a zero lower bound for the first bucket.
	nonnegative bool

	// incompatible marks differing histogram layouts that invalidate the distribution.
	incompatible bool

	// hasGap marks an uncovered interval that overlaps this bucket.
	hasGap bool
}

func (t *bucketTotals) bucket(calculation storage.Calculation, period query.ActivityBucket, combine bool) storage.MetricBucket {
	bucket := storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, Coverage: t.coverage}
	switch {
	case calculation == storage.Percentiles:
		percentiles, coverage := t.percentiles()
		bucket.Percentiles = percentiles
		bucket.Coverage = bucket.Coverage.Merge(coverage)
	case calculation == storage.LastValue && !combine:
		if t.coverage.HasValue() {
			bucket.IntValue, bucket.DoubleValue = t.latestInt, t.latestDouble
		}
	case t.coverage.HasValue():
		value := t.value
		bucket.DoubleValue = &value
	}
	if t.hasGap && bucket.Coverage == storage.Observed {
		bucket.Coverage = storage.Partial
	}
	return bucket
}
