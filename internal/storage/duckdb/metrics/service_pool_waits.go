package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

type poolWaitInterval struct {
	start, end uint64
}

type poolWaitOperand struct {
	increase float64
	coverage storage.Coverage
}

type poolWaitPair struct {
	events, milliseconds poolWaitOperand
	bucket               int
}

type poolWaitBucket struct {
	events, milliseconds, seconds float64
	coverage                      storage.Coverage
}

// poolWaitIntervals pairs counter increases before reducing a pool's rates to dashboard buckets.
type poolWaitIntervals map[poolWaitInterval]poolWaitPair

func (r *poolReadings) readWaitSeries(rows *sql.Rows, first *servicePoint, window *pointWindow) (*servicePoint, error) {
	raw := newBucketAggregation(window, storage.Rate)
	var series seriesBucket
	var previous *servicePoint
	point := first
	for point != nil && point.seriesKey == first.seriesKey {
		var prior *storedPoint
		if previous != nil {
			prior = &previous.storedPoint
		}
		series.addPoint(&point.storedPoint, prior, raw)
		if point.bucket >= 0 {
			interval := poolWaitInterval{start: point.startNS, end: point.collectionNS}
			if previous != nil && (point.sameCumulativeStart(prior) || point.startNS == prior.endNS) {
				interval.start = previous.collectionNS
			}
			r.waits.add(interval, point, waitIncrease(point, prior, raw.cutoffNS))
		}
		previous = point
		var err error
		point, err = nextServicePoint(rows)
		if err != nil {
			return nil, err
		}
	}
	series.addTo(raw)
	name := first.measurement
	r.measurements[name] = mergeSystemBuckets(r.measurements[name], raw.buckets(true, 1), addPoolValues)
	return point, nil
}

func waitIncrease(point *servicePoint, previous *storedPoint, cutoff uint64) poolWaitOperand {
	if point.stale() {
		return poolWaitOperand{coverage: storage.Stale}
	}
	_, timed := point.elapsedNS(previous, cutoff)
	increase, valid := point.count(previous)
	if !timed || !valid {
		return poolWaitOperand{coverage: storage.Unavailable}
	}
	if point.measurement == "wait_ns" {
		increase /= nanosecondsPerMillisecond
	}
	return poolWaitOperand{increase: increase, coverage: storage.Observed}
}

func (w poolWaitIntervals) add(interval poolWaitInterval, point *servicePoint, operand poolWaitOperand) {
	pair := w[interval]
	// Assign matched pairs to the wait-event bucket even when individual instruments straddle its boundary.
	if point.measurement == "waits" || pair.events.coverage == storage.NoData {
		pair.bucket = point.bucket
	}
	dest := &pair.milliseconds
	if point.measurement == "waits" {
		dest = &pair.events
	}
	if dest.coverage != storage.NoData {
		operand = poolWaitOperand{coverage: storage.Unavailable}
	}
	*dest = operand
	w[interval] = pair
}

func (w poolWaitIntervals) buckets(count int) []poolWaitBucket {
	buckets := make([]poolWaitBucket, count)
	for interval, pair := range w {
		bucket := &buckets[pair.bucket]
		coverage := poolPairCoverage(pair.events.coverage, pair.milliseconds.coverage)
		if coverage.HasValue() && interval.start >= interval.end {
			coverage = storage.Unavailable
		}
		bucket.coverage = bucket.coverage.Merge(coverage)
		if coverage.HasValue() {
			bucket.events += pair.events.increase
			bucket.milliseconds += pair.milliseconds.increase
			bucket.seconds += seconds(interval.end - interval.start)
		}
	}
	return buckets
}

func (p *poolOverview) addWaits(waits []poolWaitBucket, measurements map[string][]storage.MetricBucket, periods []query.ActivityBucket) {
	if p.metrics.AverageWait == nil {
		p.metrics.AverageWait = make([]storage.MetricBucket, len(periods))
	}
	for i, wait := range waits {
		coverage := wait.coverage
		pools := &p.buckets[i]
		if coverage.HasValue() {
			pools.waitsPerSecond += wait.events / wait.seconds
			pools.millisecondsPerSecond += wait.milliseconds / wait.seconds
			for _, name := range []string{"waits", "wait_ms", "wait_ns"} {
				if poolBucketAt(measurements[name], i).Coverage == storage.Partial {
					coverage = storage.Partial
				}
			}
		}

		total := &p.metrics.AverageWait[i]
		total.StartTime, total.EndTime = periods[i].StartTime, periods[i].EndTime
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
