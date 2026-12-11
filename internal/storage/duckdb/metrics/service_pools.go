package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

const nanosecondsPerMillisecond = 1e6

type poolOverview struct {
	metrics *storage.PoolMetrics
	buckets []poolReporters
}

type poolReadings struct {
	measurements map[string][]storage.MetricBucket
	waits        poolWaitIntervals
	group        string
}

type poolReporters struct {
	waitCoverage, utilizationCoverage     poolCoverage
	waitsPerSecond, millisecondsPerSecond float64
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

func (p *poolOverview) readPool(rows *sql.Rows, first *servicePoint, window *pointWindow) (*servicePoint, error) {
	if p.metrics == nil {
		p.metrics = &storage.PoolMetrics{}
		p.buckets = make([]poolReporters, len(window.activity.Buckets))
	}
	if first.instanceKey == 0 {
		p.addOverflow(first, window.activity.Buckets)
		return nextServicePoint(rows)
	}
	pool := poolReadings{measurements: make(map[string][]storage.MetricBucket), waits: make(poolWaitIntervals), group: first.group}
	point := first
	for point != nil && point.group == first.group && point.instanceKey == first.instanceKey {
		measurement := point.measurement
		var err error
		switch measurement {
		case "waits", "wait_ms", "wait_ns":
			point, err = pool.readWaitSeries(rows, point, window)
		default:
			group := newInstrumentGroup(point, window)
			point, err = group.read(rows, point)
			pool.measurements[measurement] = group.metricBuckets()
		}
		if err != nil {
			return nil, err
		}
	}
	p.add(pool, window.activity.Buckets)
	return point, nil
}

func addPoolValues(a, b float64) float64 { return a + b }

// The query returns overflow after attributable readings so only the affected chart coverage changes.
func (p *poolOverview) addOverflow(point *servicePoint, periods []query.ActivityBucket) {
	m := p.metrics
	var affected []*[]storage.MetricBucket
	switch point.measurement {
	case "open":
		affected = []*[]storage.MetricBucket{&m.Open, &m.Idle, &m.InUse}
		if point.group == "sql_pool" {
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
			*values = make([]storage.MetricBucket, len(periods))
			for i, period := range periods {
				(*values)[i] = storage.MetricBucket{StartTime: period.StartTime, EndTime: period.EndTime}
			}
		}
		bucket := &(*values)[point.bucket]
		bucket.Coverage = bucket.Coverage.Merge(storage.Unavailable)
	}
}

func (p *poolOverview) add(pool poolReadings, periods []query.ActivityBucket) {
	measurements := pool.measurements
	idle, inUse := measurements["idle"], measurements["in_use"]
	open := poolOpenConnections(measurements["open"], idle, inUse, periods)
	p.metrics.Open = mergeSystemBuckets(p.metrics.Open, open, addPoolValues)
	if limits := measurements["limit"]; pool.group == "sql_pool" && (limits != nil || inUse != nil) {
		p.addUtilization(inUse, limits, periods)
	}
	if len(pool.waits) != 0 {
		p.addWaits(pool.waits.buckets(len(periods)), measurements, periods)
	}
	p.metrics.Idle = mergeSystemBuckets(p.metrics.Idle, idle, addPoolValues)
	p.metrics.InUse = mergeSystemBuckets(p.metrics.InUse, inUse, addPoolValues)
	p.metrics.Waits = mergeSystemBuckets(p.metrics.Waits, measurements["waits"], addPoolValues)
	p.metrics.Timeouts = mergeSystemBuckets(p.metrics.Timeouts, measurements["timeouts"], addPoolValues)
}

func poolBucketAt(buckets []storage.MetricBucket, i int) storage.MetricBucket {
	if len(buckets) == 0 {
		return storage.MetricBucket{}
	}
	return buckets[i]
}

func poolOpenConnections(explicit, idle, inUse []storage.MetricBucket, periods []query.ActivityBucket) []storage.MetricBucket {
	// A pool seen only through waits or timeouts still contributes a missing connection count.
	totals := make([]storage.MetricBucket, len(periods))
	for i, period := range periods {
		total := poolBucketAt(explicit, i)
		total.StartTime, total.EndTime = period.StartTime, period.EndTime
		if total.DoubleValue == nil {
			available, borrowed := poolBucketAt(idle, i), poolBucketAt(inUse, i)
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

func (p *poolOverview) addUtilization(inUse, limits []storage.MetricBucket, periods []query.ActivityBucket) {
	if p.metrics.Utilization == nil {
		p.metrics.Utilization = make([]storage.MetricBucket, len(periods))
	}
	for i, period := range periods {
		used, limit := poolBucketAt(inUse, i), poolBucketAt(limits, i)
		total := &p.metrics.Utilization[i]
		total.StartTime, total.EndTime = period.StartTime, period.EndTime
		if limit.DoubleValue != nil && *limit.DoubleValue <= 0 {
			continue // An unlimited pool does not contribute to utilization.
		}
		coverage := poolPairCoverage(used.Coverage, limit.Coverage)
		if used.DoubleValue != nil && limit.DoubleValue != nil {
			ratio := *used.DoubleValue / *limit.DoubleValue
			if total.DoubleValue == nil || *total.DoubleValue < ratio {
				total.DoubleValue = &ratio
			}
		}
		total.Coverage = p.buckets[i].utilizationCoverage.add(coverage)
	}
}

func poolPairCoverage(a, b storage.Coverage) storage.Coverage {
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
