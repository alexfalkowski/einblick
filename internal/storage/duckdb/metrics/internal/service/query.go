package service

import (
	events "github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/pool"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/series"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v3/bytes"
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
	// redisotel still emits the v1.24.0 connection metric names.
	redisConnectionsUseTimeName = semconv.DBClientConnectionsUseTimeName
)

var (
	httpServerRequestDurationName = httpconv.ServerRequestDuration{}.Name()
	httpClientRequestDurationName = httpconv.ClientRequestDuration{}.Name()
	rpcServerCallDurationName     = rpcconv.ServerCallDuration{}.Name()
	rpcClientCallDurationName     = rpcconv.ClientCallDuration{}.Name()
	dbClientOperationDurationName = dbconv.ClientOperationDuration{}.Name()
)

// NewReader creates a service metrics reader with the repository's database and query budget.
func NewReader(db *duck.DB, statements duck.Statements, config *query.Config, admission *query.Admission) *Reader {
	const dir = "queries/service_points/"
	servicePoints := strings.Concat(
		statements.MustLookup(dir+"profile.sql"),
		statements.MustLookup(dir+"stream_discovery.sql"),
		statements.MustLookup(dir+"reporter_selection.sql"),
		statements.MustLookup(dir+"filesystem_readings.sql"),
		statements.MustLookup(dir+"counter_buckets.sql"),
		statements.MustLookup(dir+"pool_waits.sql"),
		statements.MustLookup(dir+"histograms.sql"),
		statements.MustLookup(dir+"result.sql"),
	)
	return &Reader{db: db, statements: statements, config: config, admission: admission, servicePoints: servicePoints}
}

// Reader reads the standard service profile and its reporting instance IDs.
type Reader struct {
	db            *duck.DB
	statements    duck.Statements
	config        *query.Config
	admission     *query.Admission
	servicePoints string
}

// Query reads one service's measurements, instance IDs and deployments in the same transaction.
func (r *Reader) Query(ctx context.Context, filters storage.ServiceQuery) (*storage.ServiceMetrics, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return nil, err
	}

	attrs, err := resourceSelector(filters.ResourceAttributes)
	if err != nil {
		return nil, err
	}

	var result *storage.ServiceMetrics
	err = r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		window := queryWindow{Window: series.NewWindow(filters.StartTime, filters.EndTime, cutoff)}
		start := window.Periods()[0].StartTime

		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		instanceIDs, err := r.statements.InstanceIDs(ctx, tx, start, filters.EndTime, filters.Service, attrs)
		if err != nil {
			return err
		}

		args := append(window.Arguments(), filters.Service, filters.Instance, strings.Join(",", filters.Transports...),
			attrs, metrics.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE)
		rows, err := tx.QueryContext(ctx, r.servicePoints, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		result = &storage.ServiceMetrics{RetentionStart: cutoff, InstanceIDs: instanceIDs}
		if err := window.readServiceMetrics(rows, result); err != nil {
			return err
		}

		if result.HasReadings() {
			result.Deployments, err = r.deployments(ctx, tx, filters.Service, start, filters.EndTime)
			if err != nil {
				return err
			}
		}

		return tx.Commit()
	})
	if err != nil {
		return nil, err
	}

	return result, nil
}

// Deployments apply to the service even when the chart readings are filtered by worker or resource.
func (r *Reader) deployments(ctx context.Context, tx *sql.Tx, service string, start, end time.Time) ([]events.Metadata, error) {
	last := end.Add(-time.Nanosecond.Duration())
	rows, err := tx.QueryContext(ctx, r.statements.MustLookup("queries/service_deployments.sql"),
		service, query.UnixNanoseconds(start).String(), query.UnixNanoseconds(last).String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var deployments []events.Metadata
	for rows.Next() {
		var (
			deployment events.Metadata
			occurred   uint64
		)
		if err := rows.Scan(&occurred, &deployment.Type, &deployment.EnvironmentID, &deployment.ArtifactID); err != nil {
			return nil, err
		}

		deployment.EventTime = query.Timestamp(occurred)
		deployments = append(deployments, deployment)
	}
	return deployments, rows.Err()
}

type queryWindow struct {
	*series.Window
}

func (w *queryWindow) readServiceMetrics(rows *sql.Rows, s *storage.ServiceMetrics) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	periods := w.Periods()
	var filesystems filesystemMounts
	instruments := serviceInstruments{metrics: s}
	sqlPools, redisPools := pool.NewOverview(periods), pool.NewOverview(periods)
	for point != nil {
		switch point.group {
		case "filesystem":
			filesystems.add(point, len(periods))
			point, err = nextServicePoint(rows)
		case "host":
			point, err = w.readHostReporter(rows, point, s)
		case "sql_pool":
			point, err = w.readPool(rows, point, sqlPools)
		case "redis_pool":
			point, err = w.readPool(rows, point, redisPools)
		default:
			point, err = instruments.read(rows, point, w)
		}
		if err != nil {
			return err
		}
	}

	s.Filesystems = filesystems.series(periods)
	s.SQL.Pool, s.Redis.Pool = sqlPools.Metrics(), redisPools.Metrics()
	return nil
}

type serviceInstruments struct {
	metrics *storage.ServiceMetrics
	// missingGC records omitted intervals even when every observed distribution so far was empty.
	missingGC []bool
}

func (r *serviceInstruments) read(rows *sql.Rows, first *servicePoint, w *queryWindow) (*servicePoint, error) {
	group := newInstrumentGroup(first, w)
	next, err := group.read(rows, first)
	if err != nil {
		return nil, err
	}
	if first.group == "service" {
		addGroup(r.metrics, first.name, &group)
	} else {
		r.addRuntime(first.name, &group)
	}
	return next, nil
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

	resource := bytes.String(data)
	return &resource, nil
}
