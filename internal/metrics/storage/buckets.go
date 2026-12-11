package storage

// MergeBuckets combines aligned readings from another reporter. It updates
// totals in place, or takes ownership of readings when totals is nil.
func MergeBuckets(totals, readings []MetricBucket, combine func(float64, float64) float64) []MetricBucket {
	if totals == nil {
		return readings
	}
	for i, sample := range readings {
		total := &totals[i]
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
		*total.DoubleValue = combine(*total.DoubleValue, *sample.DoubleValue)
	}
	return totals
}
