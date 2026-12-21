package service

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

type runtimeInstruments struct {
	metrics *storage.ServiceMetrics
	// missingGC records omitted intervals even when every observed distribution so far was empty.
	missingGC []bool
}

func (r *runtimeInstruments) read(rows *sql.Rows, first *servicePoint, w *queryWindow) (*servicePoint, error) {
	group := newInstrumentGroup(first, w)
	next, err := group.read(rows, first)
	if err != nil {
		return nil, err
	}
	r.addRuntime(first.name, &group)
	return next, nil
}

func (r *runtimeInstruments) addRuntime(name string, group *instrumentGroup) {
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
		s.Runtime[name] = storage.MergeBuckets(s.Runtime[name], buckets, func(a, b float64) float64 { return a + b })
	} else {
		s.Runtime[name] = storage.MergeBuckets(s.Runtime[name], buckets, func(a, b float64) float64 { return max(a, b) })
	}
}

func (r *runtimeInstruments) mergeGCPauses(previous []storage.MetricBucket, group *instrumentGroup) []storage.MetricBucket {
	buckets := group.metricBuckets()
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
		r.missingGC[i] = r.missingGC[i] || group.values.HasGaps(i, group.streams)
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
