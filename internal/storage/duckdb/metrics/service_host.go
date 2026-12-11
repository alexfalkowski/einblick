package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/database/sql"
)

func (w *pointWindow) readHostReporter(rows *sql.Rows, first *servicePoint, s *storage.ServiceMetrics) (*servicePoint, error) {
	measurements := make(map[string][]storage.MetricBucket)
	point := first
	for point != nil && point.group == first.group && point.instanceKey == first.instanceKey {
		group := newInstrumentGroup(point, w)
		switch point.measurement {
		case "active", "idle", "receive", "transmit":
			// Host CPU and interface totals include activity before the reporter started.
			group.values.requireCounterBaseline = true
		}
		next, err := group.read(rows, point)
		if err != nil {
			return nil, err
		}

		measurements[point.measurement] = group.metricBuckets()
		point = next
	}

	mergeHostReporter(s, &storage.HostMetrics{
		ProcessCPU: measurements["process"], CPU: hostCPUUtilization(measurements["active"], measurements["idle"]),
		MemoryAvailable: measurements["available"], NetworkReceive: measurements["receive"], NetworkTransmit: measurements["transmit"],
	})
	return point, nil
}

func mergeHostReporter(s *storage.ServiceMetrics, reporter *storage.HostMetrics) {
	if s.Host == nil {
		s.Host = reporter
		return
	}
	highest := func(a, b float64) float64 { return max(a, b) }
	lowest := func(a, b float64) float64 { return min(a, b) }
	s.Host.ProcessCPU = mergeSystemBuckets(s.Host.ProcessCPU, reporter.ProcessCPU, highest)
	s.Host.CPU = mergeSystemBuckets(s.Host.CPU, reporter.CPU, highest)
	s.Host.MemoryAvailable = mergeSystemBuckets(s.Host.MemoryAvailable, reporter.MemoryAvailable, lowest)
	s.Host.NetworkReceive = mergeSystemBuckets(s.Host.NetworkReceive, reporter.NetworkReceive, highest)
	s.Host.NetworkTransmit = mergeSystemBuckets(s.Host.NetworkTransmit, reporter.NetworkTransmit, highest)
}

func hostCPUUtilization(active, idle []storage.MetricBucket) []storage.MetricBucket {
	if len(active) == 0 {
		active, idle = idle, nil
	}
	for i, sample := range active {
		bucket := &active[i]
		bucket.DoubleValue = nil
		if len(idle) > 0 {
			bucket.Coverage = sample.Coverage.Merge(idle[i].Coverage)
			if sample.DoubleValue != nil && idle[i].DoubleValue != nil {
				total := *sample.DoubleValue + *idle[i].DoubleValue
				if total > 0 {
					value := *sample.DoubleValue / total
					bucket.DoubleValue = &value
				}
			}
		}
		if bucket.DoubleValue == nil && bucket.Coverage.HasValue() {
			bucket.Coverage = storage.Unavailable
		}
	}
	return active
}
