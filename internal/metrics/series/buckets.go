package series

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// Aggregation combines one calculation across series in the same time window.
type Aggregation struct {
	calculation storage.Calculation
	periods     []query.ActivityBucket
	totals      []bucketTotals
	cutoffNS    uint64
	// requireCounterBaseline excludes the first absolute host reading of each sequence.
	requireCounterBaseline bool
}

// NewAggregation prepares the requested calculation for the query's bucket periods.
func NewAggregation(w *Window, calculation storage.Calculation) *Aggregation {
	periods := w.Periods()
	return &Aggregation{
		calculation: calculation, periods: periods, totals: make([]bucketTotals, len(periods)),
		cutoffNS: w.CutoffNS(),
	}
}

// NewDurationAggregation combines histogram durations using zero as their lower bound.
func NewDurationAggregation(w *Window) *Aggregation {
	aggregation := NewAggregation(w, storage.Percentiles)
	for i := range aggregation.totals {
		aggregation.totals[i].nonnegative = true
	}
	return aggregation
}

// RequireBaseline excludes the first counter observation when it has no prior reading.
func (a *Aggregation) RequireBaseline() {
	a.requireCounterBaseline = true
}

// HasGaps reports missing series or intervals within one bucket.
func (a *Aggregation) HasGaps(index, seriesCount int) bool {
	total := &a.totals[index]
	return total.reportingSeries < seriesCount || total.hasGap
}

// AddDistribution adds a histogram already reduced to one query bucket.
func (a *Aggregation) AddDistribution(point *Point, missingBaseline bool) {
	total := &a.totals[point.Bucket]
	total.reportingSeries++
	if !total.addHistogram(point, nil) || missingBaseline {
		total.coverage = total.coverage.Merge(storage.Unavailable)
	}
}

// AddHistogramRate combines a histogram bucket's count and elapsed time as a rate.
func (a *Aggregation) AddHistogramRate(point *Point, elapsed float64, missingBaseline bool) (float64, bool) {
	total := &a.totals[point.Bucket]
	total.reportingSeries++
	if missingBaseline {
		total.coverage = total.coverage.Merge(storage.Unavailable)
	}
	if elapsed > 0 {
		rate := float64(point.Histogram.GetCount()) / elapsed
		total.value += rate
		total.coverage = total.coverage.Merge(storage.Observed)
		return rate, true
	}
	return 0, false
}

// CombinedBuckets returns one result per period and accounts for missing reporters.
func (a *Aggregation) CombinedBuckets(seriesCount int) []storage.MetricBucket {
	buckets := make([]storage.MetricBucket, len(a.periods))
	for i := range buckets {
		buckets[i] = a.CombinedBucket(i, seriesCount)
	}
	return buckets
}

// CombinedBucket combines one period using the number of series expected to report in it.
func (a *Aggregation) CombinedBucket(index, seriesCount int) storage.MetricBucket {
	total := &a.totals[index]
	bucket := total.bucket(a.calculation, a.periods[index])
	if a.calculation == storage.LastValue && bucket.Coverage.HasValue() {
		value := total.value
		bucket.DoubleValue = &value
	}
	if bucket.Coverage == storage.Observed && total.reportingSeries < seriesCount {
		bucket.Coverage = storage.Partial
	}
	return bucket
}

// IndividualBuckets preserves the original numeric type of each last value.
func (a *Aggregation) IndividualBuckets() []storage.MetricBucket {
	buckets := make([]storage.MetricBucket, len(a.periods))
	for i, period := range a.periods {
		total := &a.totals[i]
		buckets[i] = total.bucket(a.calculation, period)
		if a.calculation == storage.LastValue && buckets[i].Coverage.HasValue() {
			buckets[i].IntValue, buckets[i].DoubleValue = total.latestInt, total.latestDouble
		}
	}
	return buckets
}

// Reset discards the previous series's totals so the same window can serve the next series.
func (a *Aggregation) Reset() {
	for i := range a.totals {
		a.totals[i] = bucketTotals{nonnegative: a.totals[i].nonnegative}
	}
}

// markGap records time omitted between delta intervals or across a cumulative reset.
func (a *Aggregation) markGap(p, previous *Point) {
	if a.calculation == storage.LastValue {
		return
	}
	if !previous.Recorded() || !p.Recorded() {
		return
	}
	if p.StartNS <= previous.EndNS || p.StartNS >= p.EndNS {
		return
	}

	// The previous collection time is in its assigned bucket, or before the requested range.
	gapEnd := query.Timestamp(p.StartNS)
	for i := max(previous.Bucket, 0); i <= p.Bucket && a.periods[i].StartTime.Before(gapEnd); i++ {
		a.totals[i].hasGap = true
	}
}

// Bucket accumulates one metric series within one time bucket.
type Bucket struct {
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

// Index identifies the active bucket in the query window.
func (s *Bucket) Index() int {
	return s.index
}

// Rate returns the current bucket's rate when it has usable intervals.
func (s *Bucket) Rate() (float64, bool) {
	if !s.coverage.HasValue() {
		return 0, false
	}
	return s.value / s.duration, true
}

// AddPoint applies the next observation from the same series, flushing older buckets.
func (s *Bucket) AddPoint(point, previous *Point, a *Aggregation) {
	a.markGap(point, previous)
	if point.Bucket < 0 {
		return
	}
	if previous == nil || previous.Bucket != point.Bucket {
		a.totals[point.Bucket].reportingSeries++
	}
	if point.Bucket != s.index {
		s.AddTo(a)
		*s = Bucket{index: point.Bucket}
	}

	switch {
	case a.calculation == storage.LastValue:
		s.setLatest(point)
	case point.Stale():
		s.coverage = s.coverage.Merge(storage.Stale)
	default:
		s.addInterval(point, previous, a)
	}
}

func (s *Bucket) setLatest(point *Point) {
	s.latestInt, s.latestDouble = nil, nil
	switch value := point.Number.GetValue().(type) {
	case *metrics.NumberDataPoint_AsInt:
		s.latestInt = &value.AsInt
	case *metrics.NumberDataPoint_AsDouble:
		s.latestDouble = &value.AsDouble
	}

	s.value, _ = numericValue(point.Number)

	switch {
	case point.Stale():
		s.coverage = storage.Stale
	case point.Number.GetValue() != nil && point.Recorded():
		s.coverage = storage.Observed
	default:
		s.coverage = storage.Unavailable
	}
}

func (s *Bucket) addInterval(point, previous *Point, a *Aggregation) {
	if a.calculation == storage.Percentiles {
		total := &a.totals[s.index]
		usable := point.hasUsableDistribution(previous, a.cutoffNS)
		if !usable || !total.addHistogram(point, previous) {
			s.coverage = s.coverage.Merge(storage.Unavailable)
		}
		return
	}

	duration, valid := point.ElapsedNS(previous, a.cutoffNS)
	if valid && a.requireCounterBaseline {
		valid = point.hasCounterBaseline(previous)
	}
	if !valid {
		s.coverage = s.coverage.Merge(storage.Unavailable)
		return
	}

	count, valid := point.Increase(previous)
	if !valid {
		s.coverage = s.coverage.Merge(storage.Unavailable)
		return
	}

	s.value += count
	s.duration += seconds(duration)
	s.coverage = s.coverage.Merge(storage.Observed)
}

// AddTo combines series only after using each series's own elapsed time.
func (s *Bucket) AddTo(a *Aggregation) {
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

func (t *bucketTotals) bucket(calculation storage.Calculation, period query.ActivityBucket) storage.MetricBucket {
	bucket := storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime, Coverage: t.coverage}
	switch {
	case calculation == storage.Percentiles:
		percentiles, coverage := t.percentiles()
		bucket.Percentiles = percentiles
		bucket.Coverage = bucket.Coverage.Merge(coverage)
	case calculation == storage.Rate && t.coverage.HasValue():
		value := t.value
		bucket.DoubleValue = &value
	}
	if t.hasGap && bucket.Coverage == storage.Observed {
		bucket.Coverage = storage.Partial
	}
	return bucket
}
