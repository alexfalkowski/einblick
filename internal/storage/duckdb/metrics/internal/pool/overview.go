package pool

import (
	"github.com/alexfalkowski/einblick/v3/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v3/internal/storage/query"
)

// NewOverview prepares a collector for the query's aligned bucket periods.
func NewOverview(periods []query.ActivityBucket) *Overview {
	return &Overview{periods: periods}
}

// Overview combines each pool's measurements and tracks coverage across pools.
type Overview struct {
	metrics *storage.PoolMetrics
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
		if bucket.missingWaitCount && bucketAt(p.metrics.Waits, i).Coverage == storage.Observed {
			p.metrics.Waits[i].Coverage = storage.Partial
		}
		if bucket.waitCoverage.missing && bucketAt(p.metrics.AverageWait, i).Coverage == storage.Observed {
			p.metrics.AverageWait[i].Coverage = storage.Partial
		}
	}
	return p.metrics
}

// MarkOverflow marks the affected metrics when a sample lacks a pool identity.
// The query supplies these samples after the readings for named pools.
func (p *Overview) MarkOverflow(measurement string, bucketIndex int, sqlPool bool) {
	p.prepare()

	m := p.metrics
	var affected []*[]storage.MetricBucket
	switch measurement {
	case "open":
		affected = []*[]storage.MetricBucket{&m.Open, &m.Idle, &m.InUse}
		if sqlPool {
			affected = append(affected, &m.Utilization)
		}
	case "limit":
		affected = []*[]storage.MetricBucket{&m.Utilization}
	case "waits":
		affected = []*[]storage.MetricBucket{&m.Waits, &m.AverageWait}
	case "wait_ms", "wait_ns":
		affected = []*[]storage.MetricBucket{&m.AverageWait}
	case "timeouts":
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
func (p *Overview) Add(readings Readings, sqlPool bool) {
	p.prepare()

	measurements := readings.Measurements
	idle, inUse := measurements["idle"], measurements["in_use"]
	open := openConnections(measurements["open"], idle, inUse, p.periods)
	p.metrics.Open = storage.MergeBuckets(p.metrics.Open, open, sum)
	if limits := measurements["limit"]; sqlPool && (limits != nil || inUse != nil) {
		p.addUtilization(inUse, limits)
	}
	if len(readings.waits) != 0 {
		p.addWaits(readings.waitBuckets(len(p.periods)), measurements)
	}
	if sqlPool {
		p.recordMissingWaits(readings)
	}
	p.metrics.Idle = storage.MergeBuckets(p.metrics.Idle, idle, sum)
	p.metrics.InUse = storage.MergeBuckets(p.metrics.InUse, inUse, sum)
	p.metrics.Waits = storage.MergeBuckets(p.metrics.Waits, measurements["waits"], sum)
	p.metrics.Timeouts = storage.MergeBuckets(p.metrics.Timeouts, measurements["timeouts"], sum)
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
