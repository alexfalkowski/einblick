package pool

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
)

const nanosecondsPerMillisecond = 1e6

// StartWaitSeries starts a counter of wait events or elapsed wait time for this pool.
func (r *Readings) StartWaitSeries(window *series.Window, measurement storage.Measurement) WaitSeries {
	return WaitSeries{
		readings: r, measurement: measurement, cutoff: window.CutoffNS(),
		rates: NewAggregation(window, measurement),
	}
}

// WaitSeries pairs a counter's increases with the other wait counter from the same collection.
type WaitSeries struct {
	readings             *Readings
	rates                *series.Aggregation
	previous             *series.Point
	measurement          storage.Measurement
	bucket               series.Bucket
	cutoff               uint64
	previousCollectionNS uint64
}

// AddPoint consumes a chronological reading and the timestamp shared by its collection.
// A lookback reading establishes a baseline without contributing to the result.
func (s *WaitSeries) AddPoint(point *series.Point, collectionNS uint64) {
	s.bucket.AddPoint(point, s.previous, s.rates)
	if point.Bucket >= 0 {
		start := point.StartNS
		contiguous := s.previous != nil && point.StartNS == s.previous.EndNS
		if point.SameCumulativeStart(s.previous) || contiguous {
			start = s.previousCollectionNS
		}
		key := interval{start: start, end: collectionNS}
		s.readings.addWait(key, s.measurement, point.Bucket, s.increase(point))
	}
	s.previous, s.previousCollectionNS = point, collectionNS
}

// Finish merges the series's rates into the pool after the last observation.
func (s *WaitSeries) Finish() {
	s.bucket.AddTo(s.rates)
	values := s.readings.Measurements
	values[s.measurement] = storage.MergeBuckets(values[s.measurement], s.rates.CombinedBuckets(1), sum)
}

func (s *WaitSeries) increase(point *series.Point) waitIncrease {
	if point.Stale() {
		return waitIncrease{coverage: storage.Stale}
	}
	_, timed := point.ElapsedNS(s.previous, s.cutoff)
	increase, valid := point.Increase(s.previous)
	if !timed || !valid {
		return waitIncrease{coverage: storage.Unavailable}
	}
	if s.measurement == storage.PoolWaitNanoseconds {
		increase /= nanosecondsPerMillisecond
	}
	return waitIncrease{increase: increase, coverage: storage.Observed}
}
