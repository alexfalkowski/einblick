package service

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/series"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
)

// ProcessCPU identifies CPU time consumed by the process.
const ProcessCPU storage.Measurement = "process"

// ActiveCPU identifies host CPU time spent working.
const ActiveCPU storage.Measurement = "active"

// IdleCPU identifies idle host CPU time.
const IdleCPU storage.Measurement = "idle"

// AvailableMemory identifies available host memory.
const AvailableMemory storage.Measurement = "available"

// NetworkReceive identifies bytes received over the network.
const NetworkReceive storage.Measurement = "receive"

// NetworkTransmit identifies bytes sent over the network.
const NetworkTransmit storage.Measurement = "transmit"

// NewHostAggregation retains memory levels and calculates CPU and network rates.
func NewHostAggregation(window *series.Window, measurement storage.Measurement) *series.Aggregation {
	if measurement == AvailableMemory {
		return series.NewAggregation(window, storage.LastValue)
	}
	rates := series.NewAggregation(window, storage.Rate)
	hostCPU := measurement == ActiveCPU || measurement == IdleCPU
	network := measurement == NetworkReceive || measurement == NetworkTransmit
	if hostCPU || network {
		// Host CPU and interface totals include activity before the reporter started.
		rates.RequireBaseline()
	}
	return rates
}

// HostReporter holds the aligned measurements of one reporter.
type HostReporter map[storage.Measurement][]storage.MetricBucket

// MergeInto consumes this reporter's readings, retaining peak utilization and minimum available memory.
func (measurements HostReporter) MergeInto(s *storage.ServiceMetrics) {
	reporter := &storage.HostMetrics{
		ProcessCPU: measurements[ProcessCPU], CPU: hostCPUUtilization(measurements[ActiveCPU], measurements[IdleCPU]),
		MemoryAvailable: measurements[AvailableMemory],
		NetworkReceive:  measurements[NetworkReceive], NetworkTransmit: measurements[NetworkTransmit],
	}
	if s.Host == nil {
		s.Host = reporter
		return
	}
	highest := func(a, b float64) float64 { return max(a, b) }
	lowest := func(a, b float64) float64 { return min(a, b) }
	s.Host.ProcessCPU = storage.MergeBuckets(s.Host.ProcessCPU, reporter.ProcessCPU, highest)
	s.Host.CPU = storage.MergeBuckets(s.Host.CPU, reporter.CPU, highest)
	s.Host.MemoryAvailable = storage.MergeBuckets(s.Host.MemoryAvailable, reporter.MemoryAvailable, lowest)
	s.Host.NetworkReceive = storage.MergeBuckets(s.Host.NetworkReceive, reporter.NetworkReceive, highest)
	s.Host.NetworkTransmit = storage.MergeBuckets(s.Host.NetworkTransmit, reporter.NetworkTransmit, highest)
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
