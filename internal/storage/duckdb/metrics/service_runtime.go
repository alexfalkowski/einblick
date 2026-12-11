package metrics

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

func (r *serviceInstruments) addRuntime(name string, group *instrumentGroup) {
	s := r.metrics
	if s.Runtime == nil {
		s.Runtime = make(map[string][]storage.MetricBucket)
	}
	if name == storage.GoGCPauseDurationName {
		s.Runtime[name] = r.mergeGCPauses(s.Runtime[name], group)
		return
	}
	buckets := group.metricBuckets()
	if name == storage.GoMemoryAllocationsName || name == storage.GoMemoryAllocatedName {
		s.Runtime[name] = mergeSystemBuckets(s.Runtime[name], buckets, func(a, b float64) float64 { return a + b })
	} else {
		s.Runtime[name] = mergeSystemBuckets(s.Runtime[name], buckets, func(a, b float64) float64 { return max(a, b) })
	}
}

func (r *serviceInstruments) mergeGCPauses(previous []storage.MetricBucket, group *instrumentGroup) []storage.MetricBucket {
	buckets := group.distributions.buckets(true, group.streams)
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
		total := &group.distributions.totals[i]
		r.missingGC[i] = r.missingGC[i] || total.reportingSeries < group.streams || total.hasGap
		if r.missingGC[i] && bucket.Coverage == storage.Observed {
			bucket.Coverage = storage.Partial
		}
	}
	return buckets
}

func mergePauseMaximum(bucket, prior *storage.MetricBucket) {
	bucket.Coverage = bucket.Coverage.Merge(prior.Coverage)
	if prior.DoubleValue != nil && (bucket.DoubleValue == nil || *prior.DoubleValue > *bucket.DoubleValue) {
		bucket.DoubleValue, bucket.Percentiles = prior.DoubleValue, prior.Percentiles
	}
}

func mergeSystemBuckets(totals, buckets []storage.MetricBucket, combine func(float64, float64) float64) []storage.MetricBucket {
	if totals == nil {
		return buckets
	}
	for i, sample := range buckets {
		total := &totals[i]
		missingSample := total.Coverage == storage.NoData || sample.Coverage == storage.NoData
		total.Coverage = total.Coverage.Merge(sample.Coverage)
		if missingSample && total.Coverage == storage.Observed {
			total.Coverage = storage.Partial
		}
		if sample.DoubleValue == nil {
			continue
		}
		if total.DoubleValue == nil {
			total.DoubleValue = sample.DoubleValue
			continue
		}
		*total.DoubleValue = combine(*total.DoubleValue, *sample.DoubleValue)
	}
	return totals
}
