package storage

func (s *ServiceMetrics) addRuntime(name string, buckets []MetricBucket) {
	if s.Runtime == nil {
		s.Runtime = make(map[string][]MetricBucket)
	}
	if s.Runtime[name] == nil {
		s.Runtime[name] = buckets
		return
	}

	for i, sample := range buckets {
		total := &s.Runtime[name][i]
		missingSample := total.Coverage == NoData || sample.Coverage == NoData
		total.Coverage = total.Coverage.Merge(sample.Coverage)
		if missingSample && total.Coverage == Observed {
			total.Coverage = Partial
		}
		if sample.DoubleValue == nil {
			continue
		}
		if total.DoubleValue == nil {
			total.DoubleValue = sample.DoubleValue
			continue
		}
		if name == GoMemoryAllocationsName {
			*total.DoubleValue += *sample.DoubleValue
		} else {
			*total.DoubleValue = max(*total.DoubleValue, *sample.DoubleValue)
		}
	}
}
