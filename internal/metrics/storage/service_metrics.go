package storage

import (
	"maps"

	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/slices"
	"github.com/alexfalkowski/go-service/v3/time"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/semconv/v1.40.0/dbconv"
	"go.opentelemetry.io/otel/semconv/v1.43.0/goconv"
	"go.opentelemetry.io/otel/semconv/v1.43.0/rpcconv"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// otelsql constructs this instrument name when registering database connection statistics.
const sqlConnections = "db.sql.connection.open"

// GoMemoryAllocationsName identifies the heap allocation counter that ServiceMetrics converts to a rate.
var GoMemoryAllocationsName = goconv.MemoryAllocations{}.Name()

var (
	rpcServerCallDurationName     = rpcconv.ServerCallDuration{}.Name()
	dbClientOperationDurationName = dbconv.ClientOperationDuration{}.Name()
)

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

// ServiceMetrics contains server request, database client and runtime measurements for one service.
type ServiceMetrics struct {
	// RetentionStart is the cutoff applied during query admission.
	RetentionStart time.Time
	// HTTP contains the aggregate HTTP server observations.
	HTTP []RequestBucket
	// GRPC contains the aggregate gRPC server observations.
	GRPC []RequestBucket
	// SQL contains the aggregate SQL driver observations.
	SQL ClientMetrics
	// Redis contains the aggregate Redis client observations.
	Redis ClientMetrics
	// Runtime contains the per-instance runtime series.
	Runtime []RuntimeSeries
	// MoreInstances indicates that the configured result limit clipped runtime instances.
	MoreInstances bool
}

// ClientMetrics contains activity and connection readings from a database client.
type ClientMetrics struct {
	// Operations contains the aggregate client operation observations.
	Operations []RequestBucket
	// Connections contains the last observed open connection counts in each bucket.
	Connections []MetricBucket
}

// RequestBucket holds calculations over the same UTC-aligned time bucket.
type RequestBucket struct {
	// Traffic contains the total rate in operations per second.
	Traffic MetricBucket
	// Latency contains pooled percentiles in seconds, or milliseconds for Redis.
	Latency MetricBucket
	// StatusCoverage describes the available response status information.
	StatusCoverage Coverage
	// ClientErrors is the HTTP 4xx rate when available.
	ClientErrors float64
	// Errors is the HTTP 5xx, gRPC non-OK, or database operation error rate when available.
	Errors float64
}

// RuntimeSeries contains one runtime instrument for an observed instance.
type RuntimeSeries struct {
	// Instance is the original service.instance.id, which can be empty.
	Instance string
	// Name identifies the native instrument.
	Name string
	// Buckets hold the latest runtime values or an allocation rate.
	Buckets []MetricBucket
}

func (r *repository) ServiceMetrics(ctx context.Context, filters ServiceQuery) (*ServiceMetrics, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return nil, err
	}

	attrs, err := resourceSelector(filters.ResourceAttributes)
	if err != nil {
		return nil, err
	}

	var result *ServiceMetrics
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		start := filters.StartTime
		if cutoff.After(start) {
			start = cutoff
		}
		activity := query.NewActivity(start, filters.EndTime)
		last := query.UnixNanoseconds(filters.EndTime.Add(-time.Nanosecond.Duration())).String()
		args := activity.Arguments()
		statement := r.statements.MustLookup("queries/service_points.sql")

		rows, err := r.db.QueryContext(ctx, statement, query.UnixNanoseconds(cutoff).String(), args[0], last,
			args[1], args[2], filters.Service, filters.Instance, slices.Contains(filters.Transports, "http"),
			slices.Contains(filters.Transports, "grpc"), attrs,
			metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE, r.config.MaxResults+1)
		if err != nil {
			return err
		}
		defer rows.Close()

		result = &ServiceMetrics{RetentionStart: cutoff}
		return result.read(rows, activity.Buckets, r.config.MaxResults)
	})
	return result, err
}

func resourceSelector(attrs map[string]string) (*string, error) {
	if len(attrs) == 0 {
		return nil, nil
	}

	data, err := json.Marshal(attrs)
	if err != nil {
		return nil, err
	}

	resource := string(data)
	return &resource, nil
}

func (s *ServiceMetrics) read(rows *sql.Rows, periods []query.ActivityBucket, maxInstances int) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	cutoff := query.UnixNanoseconds(s.RetentionStart).Uint64()
	for point != nil {
		name, instance := point.name, point.instance
		group := newInstrumentGroup(name, periods, point.histogram != nil)

		point, err = group.read(rows, point, cutoff)
		if err != nil {
			return err
		}

		s.addGroup(name, instance, &group)
	}

	s.limitInstances(maxInstances)
	return nil
}

func (s *ServiceMetrics) addGroup(name, instance string, group *instrumentGroup) {
	switch name {
	case semconv.HTTPServerRequestDurationName:
		s.HTTP = group.requestBuckets()
	case rpcServerCallDurationName:
		s.GRPC = group.requestBuckets()
	case dbClientOperationDurationName:
		s.SQL.Operations = group.requestBuckets()
	case semconv.DBClientConnectionsUseTimeName:
		s.Redis.Operations = group.requestBuckets()
	case sqlConnections:
		s.SQL.Connections = group.metricBuckets()
	case semconv.DBClientConnectionsUsageName:
		s.Redis.Connections = group.metricBuckets()
	default:
		s.Runtime = append(s.Runtime, RuntimeSeries{Instance: instance, Name: name, Buckets: group.metricBuckets()})
	}
}

func (s *ServiceMetrics) limitInstances(maxInstances int) {
	instances := make(map[string]bool)
	for _, series := range s.Runtime {
		instances[series.Instance] = true
	}
	if len(instances) <= maxInstances {
		return
	}
	// The SQL reads one extra instance to detect truncation across all runtime instruments.
	ids := slices.Sorted(maps.Keys(instances))
	s.Runtime = slices.DeleteFunc(s.Runtime, func(series RuntimeSeries) bool { return series.Instance == ids[maxInstances] })
	s.MoreInstances = true
}

func nextServicePoint(rows *sql.Rows) (*servicePoint, error) {
	if !rows.Next() {
		return nil, rows.Err()
	}

	var point servicePoint
	var kind string
	var content []byte
	err := rows.Scan(&point.seriesKey, &point.startNS, &point.endNS, &point.temporality,
		&content, &point.bucket, &point.ambiguous, &point.name, &kind, &point.instanceKey, &point.instance)
	if err != nil {
		return nil, err
	}

	return &point, point.decode(content, kind)
}

type servicePoint struct {
	// name identifies the native instrument.
	name string
	// instance holds service.instance.id on the first row of the instrument group.
	instance string
	// storedPoint carries the native observation and interval metadata.
	storedPoint
	// instanceKey groups observations from the same runtime instance.
	instanceKey int64
}
