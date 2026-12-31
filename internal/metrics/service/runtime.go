package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
)

// NewRuntimeAggregation selects levels, allocation rates or pause percentiles for one runtime instrument.
func NewRuntimeAggregation(window *series.Window, name string) *series.Aggregation {
	if name == storage.GoGCPauseDurationName {
		return series.NewDurationAggregation(window)
	}
	if isAllocationCounter(name) {
		return series.NewAggregation(window, storage.Rate)
	}
	return series.NewAggregation(window, storage.LastValue)
}

// Runtime accumulates per-reporter runtime instruments across one query window.
type Runtime struct {
	// Metrics contains the merged buckets keyed by instrument name.
	Metrics map[string][]storage.MetricBucket
	// missingGC records omitted intervals even when every observed distribution so far was empty.
	missingGC []bool
}

// Add combines one reporter's instrument, summing allocation rates and keeping peak levels.
func (r *Runtime) Add(name string, values *series.Aggregation, streams int) {
	if r.Metrics == nil {
		r.Metrics = make(map[string][]storage.MetricBucket)
	}
	if name == storage.GoGCPauseDurationName {
		r.Metrics[name] = r.mergeGCPauses(r.Metrics[name], values, streams)
		return
	}
	buckets := values.CombinedBuckets(streams)
	if isAllocationCounter(name) {
		r.Metrics[name] = storage.MergeBuckets(r.Metrics[name], buckets, func(a, b float64) float64 { return a + b })
	} else {
		r.Metrics[name] = storage.MergeBuckets(r.Metrics[name], buckets, func(a, b float64) float64 { return max(a, b) })
	}
}

func (r *Runtime) mergeGCPauses(previous []storage.MetricBucket, values *series.Aggregation, streams int) []storage.MetricBucket {
	buckets := values.CombinedBuckets(streams)
	if r.missingGC == nil {
		r.missingGC = make([]bool, len(buckets))
	}
	for i := range buckets {
		bucket := &buckets[i]
		if bucket.Percentiles != nil {
			bucket.DoubleValue = bucket.Percentiles.P95
		}
		if previous != nil {
			mergePauseMaximum(bucket, &previous[i])
		}
		// A reporter can supply a complete histogram with no pauses and therefore no p95.
		r.missingGC[i] = r.missingGC[i] || values.HasGaps(i, streams)
		if r.missingGC[i] && bucket.Coverage == storage.Observed {
			bucket.Coverage = storage.Partial
		}
	}
	return buckets
}

func mergePauseMaximum(bucket, prior *storage.MetricBucket) {
	bucket.Coverage = bucket.Coverage.Merge(prior.Coverage)
	if prior.DoubleValue == nil {
		return
	}
	usePrior := bucket.DoubleValue == nil || *prior.DoubleValue > *bucket.DoubleValue
	if usePrior {
		bucket.DoubleValue, bucket.Percentiles = prior.DoubleValue, prior.Percentiles
	}
}

func isAllocationCounter(name string) bool {
	return name == storage.GoMemoryAllocationsName || name == storage.GoMemoryAllocatedName
}
