package pool

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/time"
)

// Readings contains the measurements and wait intervals from one pool.
type Readings struct {
	// Measurements holds the aligned buckets returned for each measurement.
	Measurements map[string][]storage.MetricBucket

	waits map[interval]waitPair
}

// WaitInterval contains the increase from one wait counter over a collection interval.
type WaitInterval struct {
	// StartNS is the start of the collection interval in Unix nanoseconds.
	StartNS uint64
	// EndNS is the end of the collection interval in Unix nanoseconds.
	EndNS uint64
	// Increase counts events or measures elapsed wait in milliseconds.
	Increase float64
	// Bucket is the index of the period containing the observation.
	Bucket int
	// Coverage describes whether the increase could be calculated.
	Coverage storage.Coverage
	// CountsEvents distinguishes the event count from the elapsed wait.
	CountsEvents bool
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

// AddWait pairs the count and elapsed wait increases from the same interval.
func (r *Readings) AddWait(sample WaitInterval) {
	if r.waits == nil {
		r.waits = make(map[interval]waitPair)
	}
	key := interval{start: sample.StartNS, end: sample.EndNS}
	pair := r.waits[key]
	// Assign matched pairs to the wait-event bucket even when individual instruments straddle its boundary.
	if sample.CountsEvents || pair.events.coverage == storage.NoData {
		pair.bucket = sample.Bucket
	}
	var dest *waitIncrease
	if sample.CountsEvents {
		dest = &pair.events
	} else {
		dest = &pair.milliseconds
	}
	if dest.coverage == storage.NoData {
		*dest = waitIncrease{increase: sample.Increase, coverage: sample.Coverage}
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
	missingCount := readings.Measurements["waits"] == nil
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

func (p *Overview) addWaits(waits []waitBucket, measurements map[string][]storage.MetricBucket) {
	if p.metrics.AverageWait == nil {
		p.metrics.AverageWait = make([]storage.MetricBucket, len(p.periods))
	}
	for i, wait := range waits {
		coverage := wait.coverage
		pools := &p.buckets[i]
		if coverage.HasValue() {
			pools.waitsPerSecond += wait.events / wait.seconds
			pools.millisecondsPerSecond += wait.milliseconds / wait.seconds
			for _, name := range []string{"waits", "wait_ms", "wait_ns"} {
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
