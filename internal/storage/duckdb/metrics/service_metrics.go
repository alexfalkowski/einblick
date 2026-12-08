package metrics

import (
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/database/sql"
	"github.com/alexfalkowski/go-service/v3/encoding/json"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/alexfalkowski/go-service/v3/time"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/semconv/v1.45.0/dbconv"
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

var (
	httpServerRequestDurationName = httpconv.ServerRequestDuration{}.Name()
	httpClientRequestDurationName = httpconv.ClientRequestDuration{}.Name()
	rpcServerCallDurationName     = rpcconv.ServerCallDuration{}.Name()
	rpcClientCallDurationName     = rpcconv.ClientCallDuration{}.Name()
	dbClientOperationDurationName = dbconv.ClientOperationDuration{}.Name()
)

func (r *repository) ServiceMetrics(ctx context.Context, filters storage.ServiceQuery) (*storage.ServiceMetrics, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return nil, err
	}

	attrs, err := resourceSelector(filters.ResourceAttributes)
	if err != nil {
		return nil, err
	}

	var result *storage.ServiceMetrics
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		window := newPointWindow(filters.StartTime, filters.EndTime, cutoff)
		start := window.activity.Buckets[0].StartTime

		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		instanceIDs, err := r.statements.InstanceIDs(ctx, tx, start, filters.EndTime, filters.Service, attrs)
		if err != nil {
			return err
		}

		args := append(window.args(), filters.Service, filters.Instance, strings.Join(",", filters.Transports...), attrs,
			metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE)
		rows, err := tx.QueryContext(ctx, r.statements.MustLookup("queries/service_points.sql"), args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		result = &storage.ServiceMetrics{RetentionStart: cutoff, InstanceIDs: instanceIDs}
		if err := window.readServiceMetrics(rows, result); err != nil {
			return err
		}

		return tx.Commit()
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

func (w *pointWindow) readServiceMetrics(rows *sql.Rows, s *storage.ServiceMetrics) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	periods := w.activity.Buckets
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

		group := newInstrumentGroup(point.name, w, point.histogram != nil)

		next, err := group.read(rows, point)
		if err != nil {
			return err
		}

		if point.instanceKey == 0 {
			addGroup(s, point.name, &group)
		} else {
			addRuntime(s, point.name, group.metricBuckets())
		}
		point = next
	}

	s.Filesystems = filesystems.series(periods)
	return nil
}

func addGroup(s *storage.ServiceMetrics, name string, group *instrumentGroup) {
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
