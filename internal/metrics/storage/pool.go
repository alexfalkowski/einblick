package storage

// PoolMetrics contains the overview or exact-instance readings for one database client.
type PoolMetrics struct {
	// Open gives the total number of open connections.
	Open []MetricBucket
	// Idle gives open connections that the pool can lend.
	Idle []MetricBucket
	// InUse gives open connections that have been borrowed.
	InUse []MetricBucket
	// Waits gives reported acquisitions that waited per second.
	Waits []MetricBucket
	// AverageWait gives milliseconds per reported wait across pools with paired readings.
	AverageWait []MetricBucket
	// Utilization gives the highest in-use share of a configured SQL connection limit.
	Utilization []MetricBucket
	// Timeouts gives Redis pool acquisition timeouts per second.
	Timeouts []MetricBucket
}
