package pool

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v4/time"
)

// NewReadings prepares the measurements of a single pool.
func NewReadings() Readings {
	return Readings{Measurements: make(map[storage.Measurement][]storage.MetricBucket)}
}

// Readings contains the measurements and wait intervals from one pool.
type Readings struct {
	// Measurements holds the aligned buckets returned for each measurement.
	Measurements map[storage.Measurement][]storage.MetricBucket

	waits map[interval]waitPair
}

type interval struct {
	start, end uint64
}

type waitIncrease struct {
	increase float64
	coverage storage.Coverage
}

type waitPair struct {
	events, milliseconds waitIncrease
	bucket               int
}

type waitBucket struct {
	events, milliseconds, seconds float64
	coverage                      storage.Coverage
}

// addWait pairs the count and elapsed wait increases from the same interval.
func (r *Readings) addWait(key interval, measurement storage.Measurement, bucket int, sample waitIncrease) {
	if r.waits == nil {
		r.waits = make(map[interval]waitPair)
	}
	pair := r.waits[key]
	// Assign matched pairs to the wait-event bucket even when individual instruments straddle its boundary.
	if measurement == storage.PoolWaits || pair.events.coverage == storage.NoData {
		pair.bucket = bucket
	}
	var dest *waitIncrease
	if measurement == storage.PoolWaits {
		dest = &pair.events
	} else {
		dest = &pair.milliseconds
	}
	if dest.coverage == storage.NoData {
		*dest = sample
	} else {
		*dest = waitIncrease{coverage: storage.Unavailable}
	}
	r.waits[key] = pair
}

func (r *Readings) waitBuckets(count int) []waitBucket {
	buckets := make([]waitBucket, count)
	for interval, pair := range r.waits {
		bucket := &buckets[pair.bucket]
		coverage := pairCoverage(pair.events.coverage, pair.milliseconds.coverage)
		if coverage.HasValue() && interval.start >= interval.end {
			coverage = storage.Unavailable
		}
		bucket.coverage = bucket.coverage.Merge(coverage)
		if coverage.HasValue() {
			bucket.events += pair.events.increase
			bucket.milliseconds += pair.milliseconds.increase
			bucket.seconds += float64(interval.end-interval.start) / float64(time.Second)
		}
	}
	return buckets
}

func (p *Overview) recordMissingWaits(readings Readings) {
	missingCount := readings.Measurements[storage.PoolWaits] == nil
	missingPair := len(readings.waits) == 0
	if !missingCount && !missingPair {
		return
	}

	// A SQL pool can report other measurements while its wait instruments are absent.
	for _, measurements := range readings.Measurements {
		for i, sample := range measurements {
			if sample.Coverage != storage.NoData {
				bucket := &p.buckets[i]
				bucket.missingWaitCount = bucket.missingWaitCount || missingCount
				bucket.waitCoverage.missing = bucket.waitCoverage.missing || missingPair
			}
		}
	}
}

func (p *Overview) addWaits(waits []waitBucket, measurements map[storage.Measurement][]storage.MetricBucket) {
	if p.metrics.AverageWait == nil {
		p.metrics.AverageWait = make([]storage.MetricBucket, len(p.periods))
	}
	for i, wait := range waits {
		coverage := wait.coverage
		pools := &p.buckets[i]
		if coverage.HasValue() {
			pools.waitsPerSecond += wait.events / wait.seconds
			pools.millisecondsPerSecond += wait.milliseconds / wait.seconds
			for _, name := range []storage.Measurement{storage.PoolWaits, storage.PoolWaitMilliseconds, storage.PoolWaitNanoseconds} {
				if bucketAt(measurements[name], i).Coverage == storage.Partial {
					coverage = storage.Partial
				}
			}
		}

		total := &p.metrics.AverageWait[i]
		total.StartTime, total.EndTime = p.periods[i].StartTime, p.periods[i].EndTime
		total.Coverage = pools.waitCoverage.add(coverage)
		if pools.waitsPerSecond > 0 {
			value := pools.millisecondsPerSecond / pools.waitsPerSecond
			total.DoubleValue = &value
		} else if total.Coverage.HasValue() {
			// No positive combined event rate means there is no mean to display.
			total.Coverage = storage.NoData
		}
	}
}
