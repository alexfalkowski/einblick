package storage

// HostMetrics holds host readings calculated within individual reporters before aggregation.
type HostMetrics struct {
	// ProcessCPU measures CPU seconds consumed by the process per elapsed second.
	ProcessCPU []MetricBucket
	// CPU measures the fraction of reported host CPU time outside idle.
	CPU []MetricBucket
	// MemoryAvailable measures available host memory in bytes.
	MemoryAvailable []MetricBucket
	// NetworkReceive measures the rate of received bytes.
	NetworkReceive []MetricBucket
	// NetworkTransmit measures the rate of transmitted bytes.
	NetworkTransmit []MetricBucket
}
