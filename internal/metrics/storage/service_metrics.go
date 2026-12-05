package storage

import (
	"github.com/alexfalkowski/einblick/v2/internal/database/query"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/dbconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/goconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/httpconv"
	"go.opentelemetry.io/otel/semconv/v1.45.0/rpcconv"
	metrics "go.opentelemetry.io/proto/otlp/metrics/v1"
)

const (
	// otelsql constructs this instrument name when registering database connection statistics.
	sqlConnections = "db.sql.connection.open"

	// redisotel still emits the v1.24.0 connection metric names.
	redisConnectionsUseTimeName = semconv.DBClientConnectionsUseTimeName
	redisConnectionsUsageName   = semconv.DBClientConnectionsUsageName
)

// GoMemoryAllocationsName identifies the heap allocation counter that ServiceMetrics converts to a rate.
var GoMemoryAllocationsName = goconv.MemoryAllocations{}.Name()

var (
	httpServerRequestDurationName = httpconv.ServerRequestDuration{}.Name()
	httpClientRequestDurationName = httpconv.ClientRequestDuration{}.Name()
	rpcServerCallDurationName     = rpcconv.ServerCallDuration{}.Name()
	rpcClientCallDurationName     = rpcconv.ClientCallDuration{}.Name()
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

// InstanceSeries contains readings grouped by reporting instance.
type InstanceSeries[T any] struct {
	// Series contains the selected readings.
	Series []T
	// HasMoreInstances reports whether the query omitted additional instances.
	HasMoreInstances bool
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
	// ClientErrors is the inbound HTTP 4xx rate when available.
	ClientErrors float64
	// Errors is the inbound HTTP 5xx, gRPC non-OK, or outbound HTTP or database failure rate when available.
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

// InstanceResource contains the names reported in an instance's telemetry resources.
type InstanceResource struct {
	// PodName is the reported k8s.pod.name, when present.
	PodName string
	// HostName is the reported host.name, when present.
	HostName string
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
		transports := strings.Join(",", filters.Transports...)

		rows, err := r.db.QueryContext(ctx, statement, query.UnixNanoseconds(cutoff).String(), args[0], last,
			args[1], args[2], filters.Service, filters.Instance, transports, attrs,
			metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE, r.config.MaxResults+1)
		if err != nil {
			return err
		}
		defer rows.Close()

		result = &ServiceMetrics{RetentionStart: cutoff, Instances: make(map[string]InstanceResource)}
		return result.read(rows, activity.Buckets, r.config.MaxResults)
	})
	return result, err
}

// ServiceMetrics contains server request, client, runtime and filesystem measurements for one service.
type ServiceMetrics struct {
	// RetentionStart is the cutoff applied during query admission.
	RetentionStart time.Time
	// Instances holds available resource names by exact service.instance.id for the selected series.
	Instances map[string]InstanceResource
	// HTTP contains the aggregate HTTP server observations.
	HTTP []RequestBucket
	// GRPC contains the aggregate gRPC server observations.
	GRPC []RequestBucket
	// HTTPClient contains the aggregate outbound HTTP observations.
	HTTPClient []RequestBucket
	// GRPCClient contains the aggregate outbound gRPC observations.
	GRPCClient []RequestBucket
	// SQL contains the aggregate SQL driver observations.
	SQL ClientMetrics
	// Redis contains the aggregate Redis client observations.
	Redis ClientMetrics
	// Runtime contains the per-instance runtime series.
	Runtime InstanceSeries[RuntimeSeries]
	// Filesystems contains the observed filesystems by instance and mountpoint.
	Filesystems FilesystemMetrics
}

func (s *ServiceMetrics) read(rows *sql.Rows, periods []query.ActivityBucket, maxInstances int) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	cutoff := query.UnixNanoseconds(s.RetentionStart).Uint64()
	var filesystems filesystemMounts
	for point != nil {
		if !strings.IsEmpty(point.resource.PodName) || !strings.IsEmpty(point.resource.HostName) {
			s.Instances[point.instance] = point.resource
		}
		if point.isFilesystem() {
			filesystems.add(point, len(periods))
			point, err = nextServicePoint(rows)
			if err != nil {
				return err
			}
			continue
		}

		name, instance, instanceKey := point.name, point.instance, point.instanceKey
		group := newInstrumentGroup(name, periods, point.histogram != nil)

		point, err = group.read(rows, point, cutoff)
		if err != nil {
			return err
		}

		if instanceKey > int64(maxInstances) {
			s.Runtime.HasMoreInstances = true
			continue
		}
		s.addGroup(name, instance, &group)
	}

	s.Filesystems = filesystems.series(periods)
	return nil
}

func (s *ServiceMetrics) addGroup(name, instance string, group *instrumentGroup) {
	switch name {
	case httpServerRequestDurationName:
		s.HTTP = group.requestBuckets()
	case rpcServerCallDurationName:
		s.GRPC = group.requestBuckets()
	case httpClientRequestDurationName:
		s.HTTPClient = group.requestBuckets()
	case rpcClientCallDurationName:
		s.GRPCClient = group.requestBuckets()
	case dbClientOperationDurationName:
		s.SQL.Operations = group.requestBuckets()
	case redisConnectionsUseTimeName:
		s.Redis.Operations = group.requestBuckets()
	case sqlConnections:
		s.SQL.Connections = group.metricBuckets()
	case redisConnectionsUsageName:
		s.Redis.Connections = group.metricBuckets()
	default:
		s.Runtime.Series = append(s.Runtime.Series, RuntimeSeries{Instance: instance, Name: name, Buckets: group.metricBuckets()})
	}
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
