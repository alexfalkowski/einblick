package metrics

import "github.com/alexfalkowski/einblick/v2/internal/metrics/storage"

func addRuntime(s *storage.ServiceMetrics, name string, buckets []storage.MetricBucket) {
	if s.Runtime == nil {
		s.Runtime = make(map[string][]storage.MetricBucket)
	}
	if s.Runtime[name] == nil {
		s.Runtime[name] = buckets
		return
	}

	for i, sample := range buckets {
		total := &s.Runtime[name][i]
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
		if name == storage.GoMemoryAllocationsName {
			*total.DoubleValue += *sample.DoubleValue
		} else {
			*total.DoubleValue = max(*total.DoubleValue, *sample.DoubleValue)
		}
	}
}
