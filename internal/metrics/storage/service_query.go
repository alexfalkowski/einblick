package storage

import "github.com/alexfalkowski/go-service/v3/time"

// ServiceQuery selects the standard instruments for a service over a time range.
type ServiceQuery struct {
	// StartTime is the inclusive collection-time bound.
	StartTime time.Time
	// EndTime is the exclusive collection-time bound.
	EndTime time.Time
	// ResourceAttributes narrows the selection by exact string attributes.
	ResourceAttributes map[string]string
	// Service is the exact resource service.name.
	Service string
	// Instance is the exact resource service.instance.id. Empty includes all instances.
	Instance string
	// Transports enables the HTTP and gRPC server instruments.
	Transports []string
}

// ClientMetrics contains activity and connection readings from a database client.
type ClientMetrics struct {
	// Pool contains connection pool measurements when at least one is reported.
	Pool *PoolMetrics
	// Operations contains the aggregate client operation observations.
	Operations []RequestBucket
}

// HasReadings reports whether the client recorded operations or pool measurements.
func (c ClientMetrics) HasReadings() bool {
	return len(c.Operations) > 0 || c.Pool != nil
}

// RequestBucket holds calculations over the same UTC-aligned time bucket.
type RequestBucket struct {
	// Traffic contains the total rate in operations per second.
	Traffic MetricBucket
	// Latency contains pooled percentiles in seconds, or milliseconds for Redis.
	Latency MetricBucket
	// StatusCoverage describes the available response status information.
	StatusCoverage Coverage
	// ClientErrors is the inbound HTTP 4xx rate when available.
	ClientErrors float64
	// Errors is the inbound HTTP 5xx, gRPC non-OK, or outbound HTTP or database failure rate when available.
	Errors float64
}
