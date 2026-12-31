package pool

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
)

// Idle identifies open connections available to borrow.
const Idle storage.Measurement = "idle"

// InUse identifies open connections currently borrowed.
const InUse storage.Measurement = "in_use"

// NewAggregation retains connection levels and calculates rates for wait and timeout counters.
func NewAggregation(window *series.Window, measurement storage.Measurement) *series.Aggregation {
	if measurement.IsPoolWait() || measurement == storage.PoolTimeouts {
		return series.NewAggregation(window, storage.Rate)
	}
	return series.NewAggregation(window, storage.LastValue)
}

// NewOverview collects readings for one SQL or Redis group across the query's bucket periods.
func NewOverview(group storage.InstrumentGroup, periods []query.ActivityBucket) *Overview {
	return &Overview{group: group, periods: periods}
}

// Overview combines each pool's measurements and tracks coverage across pools.
type Overview struct {
	metrics *storage.PoolMetrics
	group   storage.InstrumentGroup
	periods []query.ActivityBucket
	buckets []reporterBucket
}

type reporterBucket struct {
	waitCoverage, utilizationCoverage     poolCoverage
	waitsPerSecond, millisecondsPerSecond float64
	missingWaitCount                      bool
}

type poolCoverage struct {
	coverage storage.Coverage
	missing  bool
}

func (c *poolCoverage) add(coverage storage.Coverage) storage.Coverage {
	c.missing = c.missing || coverage == storage.NoData
	c.coverage = c.coverage.Merge(coverage)
	if c.missing && c.coverage == storage.Observed {
		return storage.Partial
	}
	return c.coverage
}

// Metrics returns the combined readings, or nil when the query found no pool data.
func (p *Overview) Metrics() *storage.PoolMetrics {
	for i, bucket := range p.buckets {
		waits, average := p.metrics.Waits, p.metrics.AverageWait
		if bucket.missingWaitCount && bucketAt(waits, i).Coverage == storage.Observed {
			waits[i].Coverage = storage.Partial
		}
		if bucket.waitCoverage.missing && bucketAt(average, i).Coverage == storage.Observed {
			average[i].Coverage = storage.Partial
		}
	}
	return p.metrics
}

// MarkOverflow marks the affected metrics when a sample lacks a pool identity.
// Call it after adding the readings for named pools.
func (p *Overview) MarkOverflow(measurement storage.Measurement, bucketIndex int) {
	p.prepare()

	m := p.metrics
	var affected []*[]storage.MetricBucket
	switch {
	case measurement == storage.PoolOpen:
		affected = []*[]storage.MetricBucket{&m.Open, &m.Idle, &m.InUse}
		if p.group == storage.SQLPoolGroup {
			affected = append(affected, &m.Utilization)
		}
	case measurement == storage.PoolLimit:
		affected = []*[]storage.MetricBucket{&m.Utilization}
	case measurement == storage.PoolWaits:
		affected = []*[]storage.MetricBucket{&m.Waits, &m.AverageWait}
	case measurement.IsPoolWaitDuration():
		affected = []*[]storage.MetricBucket{&m.AverageWait}
	case measurement == storage.PoolTimeouts:
		affected = []*[]storage.MetricBucket{&m.Timeouts}
	}
	for _, values := range affected {
		if *values == nil {
			*values = make([]storage.MetricBucket, len(p.periods))
			for i, period := range p.periods {
				(*values)[i] = storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime}
			}
		}
		bucket := &(*values)[bucketIndex]
		bucket.Coverage = bucket.Coverage.Merge(storage.Unavailable)
	}
}

// Add combines the aligned readings from one identified pool with the overview.
func (p *Overview) Add(readings Readings) {
	p.prepare()

	measurements := readings.Measurements
	idle, inUse := measurements[Idle], measurements[InUse]
	open := openConnections(measurements[storage.PoolOpen], idle, inUse, p.periods)
	p.metrics.Open = storage.MergeBuckets(p.metrics.Open, open, sum)

	limits := measurements[storage.PoolLimit]
	hasUtilizationData := limits != nil || inUse != nil
	if p.group == storage.SQLPoolGroup && hasUtilizationData {
		p.addUtilization(inUse, limits)
	}
	if len(readings.waits) != 0 {
		p.addWaits(readings.waitBuckets(len(p.periods)), measurements)
	}
	if p.group == storage.SQLPoolGroup {
		p.recordMissingWaits(readings)
	}
	p.metrics.Idle = storage.MergeBuckets(p.metrics.Idle, idle, sum)
	p.metrics.InUse = storage.MergeBuckets(p.metrics.InUse, inUse, sum)
	p.metrics.Waits = storage.MergeBuckets(p.metrics.Waits, measurements[storage.PoolWaits], sum)
	p.metrics.Timeouts = storage.MergeBuckets(p.metrics.Timeouts, measurements[storage.PoolTimeouts], sum)
}

func (p *Overview) prepare() {
	if p.metrics == nil {
		p.metrics = &storage.PoolMetrics{}
		p.buckets = make([]reporterBucket, len(p.periods))
	}
}

func sum(a, b float64) float64 {
	return a + b
}

func bucketAt(buckets []storage.MetricBucket, i int) storage.MetricBucket {
	if len(buckets) == 0 {
		return storage.MetricBucket{}
	}
	return buckets[i]
}

func openConnections(explicit, idle, inUse []storage.MetricBucket, periods []query.ActivityBucket) []storage.MetricBucket {
	// A pool seen only through waits or timeouts still contributes a missing connection count.
	totals := make([]storage.MetricBucket, len(periods))
	for i, period := range periods {
		total := bucketAt(explicit, i)
		total.StartTime, total.EndTime = period.StartTime, period.EndTime
		if total.DoubleValue == nil {
			available, borrowed := bucketAt(idle, i), bucketAt(inUse, i)
			total.Coverage = total.Coverage.Merge(available.Coverage.Merge(borrowed.Coverage))
			switch {
			case available.DoubleValue != nil && borrowed.DoubleValue != nil:
				value := *available.DoubleValue + *borrowed.DoubleValue
				total.DoubleValue = &value
			case available.DoubleValue != nil:
				value := *available.DoubleValue
				total.DoubleValue, total.Coverage = &value, storage.Partial
			case borrowed.DoubleValue != nil:
				value := *borrowed.DoubleValue
				total.DoubleValue, total.Coverage = &value, storage.Partial
			}
		}
		totals[i] = total
	}
	return totals
}

func (p *Overview) addUtilization(inUse, limits []storage.MetricBucket) {
	if p.metrics.Utilization == nil {
		p.metrics.Utilization = make([]storage.MetricBucket, len(p.periods))
	}
	for i, period := range p.periods {
		used, limit := bucketAt(inUse, i), bucketAt(limits, i)
		total := &p.metrics.Utilization[i]
		total.StartTime, total.EndTime = period.StartTime, period.EndTime
		if limit.DoubleValue != nil && *limit.DoubleValue <= 0 {
			continue // An unlimited pool does not contribute to utilization.
		}
		coverage := pairCoverage(used.Coverage, limit.Coverage)
		if used.DoubleValue != nil && limit.DoubleValue != nil {
			ratio := *used.DoubleValue / *limit.DoubleValue
			if total.DoubleValue == nil || *total.DoubleValue < ratio {
				total.DoubleValue = &ratio
			}
		}
		total.Coverage = p.buckets[i].utilizationCoverage.add(coverage)
	}
}

func pairCoverage(a, b storage.Coverage) storage.Coverage {
	if a.HasValue() && b.HasValue() {
		return a.Merge(b)
	}
	if a == storage.Stale || b == storage.Stale {
		return storage.Stale
	}
	if a == storage.NoData && b == storage.NoData {
		return storage.NoData
	}
	return storage.Unavailable
}
