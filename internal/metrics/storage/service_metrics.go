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
		if cutoff.After(filters.StartTime) {
			filters.StartTime = cutoff
		}

		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		instanceIDs, err := r.statements.InstanceIDs(ctx, tx, filters.StartTime, filters.EndTime, filters.Service, attrs)
		if err != nil {
			return err
		}

		result = &ServiceMetrics{RetentionStart: cutoff, InstanceIDs: instanceIDs}
		if err := r.readServiceCharts(ctx, tx, filters, attrs, result); err != nil {
			return err
		}

		return tx.Commit()
	})
	return result, err
}

func (r *repository) readServiceCharts(ctx context.Context, tx *sql.Tx, filters ServiceQuery, attrs *string, result *ServiceMetrics) error {
	activity := query.NewActivity(filters.StartTime, filters.EndTime)
	args := activity.Arguments()
	last := query.UnixNanoseconds(filters.EndTime.Add(-time.Nanosecond.Duration())).String()
	statement := r.statements.MustLookup("queries/service_points.sql")
	transports := strings.Join(",", filters.Transports...)

	rows, err := tx.QueryContext(ctx, statement, query.UnixNanoseconds(result.RetentionStart).String(), args[0], last,
		args[1], args[2], filters.Service, filters.Instance, transports, attrs,
		metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE)
	if err != nil {
		return err
	}
	defer rows.Close()

	return result.read(rows, activity.Buckets)
}

// ServiceMetrics contains server request, client, runtime and filesystem measurements for one service.
type ServiceMetrics struct {
	// RetentionStart is the cutoff applied during query admission.
	RetentionStart time.Time
	// Runtime holds service-level or exact-instance runtime readings by instrument.
	Runtime map[string][]MetricBucket
	// InstanceIDs lists reporting instance IDs independently of the selected instance.
	InstanceIDs []string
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
	// Filesystems contains the observed filesystems by mountpoint.
	Filesystems []FilesystemSeries
}

func (s *ServiceMetrics) read(rows *sql.Rows, periods []query.ActivityBucket) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	cutoff := query.UnixNanoseconds(s.RetentionStart).Uint64()
	var filesystems filesystemMounts
	for point != nil {
		if point.isFilesystem() {
			filesystems.add(point, len(periods))

			point, err = nextServicePoint(rows)
			if err != nil {
				return err
			}

			continue
		}

		group := newInstrumentGroup(point.name, periods, point.histogram != nil)

		next, err := group.read(rows, point, cutoff)
		if err != nil {
			return err
		}

		if point.instanceKey == 0 {
			s.addGroup(point.name, &group)
		} else {
			s.addRuntime(point.name, group.metricBuckets())
		}
		point = next
	}

	s.Filesystems = filesystems.series(periods)
	return nil
}

func (s *ServiceMetrics) addGroup(name string, group *instrumentGroup) {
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
