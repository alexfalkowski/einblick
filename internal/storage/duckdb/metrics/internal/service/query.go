package service

import (
	events "github.com/alexfalkowski/einblick/v2/internal/events/storage"
	"github.com/alexfalkowski/einblick/v2/internal/metrics/storage"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/pool"
	"github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/metrics/internal/series"
	duck "github.com/alexfalkowski/einblick/v2/internal/storage/duckdb/sql"
	"github.com/alexfalkowski/einblick/v2/internal/storage/query"
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/database/sql"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/time"
	v1 "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// NewReader creates a service metrics reader with the repository's database and query budget.
func NewReader(db *duck.DB, statements duck.Statements, config *query.Config, admission *query.Admission) *Reader {
	const dir = "queries/service_points/"
	resources := statements.MustLookup("queries/service_resources.sql")
	serviceInstances := strings.Concat(
		statements.MustLookup("queries/service_resource_activity.sql"),
		resources,
		statements.MustLookup("queries/service_instances.sql"),
	)
	servicePoints := strings.Concat(
		statements.MustLookup(dir+"profile.sql"),
		statements.MustLookup(dir+"stream_discovery.sql"),
		resources,
		statements.MustLookup(dir+"reporter_selection.sql"),
		statements.MustLookup(dir+"filesystem_readings.sql"),
		statements.MustLookup(dir+"counter_buckets.sql"),
		statements.MustLookup(dir+"pool_waits.sql"),
		statements.MustLookup(dir+"histograms.sql"),
		statements.MustLookup(dir+"result.sql"),
	)
	return &Reader{
		db: db, statements: statements, config: config, admission: admission,
		serviceInstances: serviceInstances, servicePoints: servicePoints,
	}
}

// Reader reads the standard service profile and its reporting instance IDs.
type Reader struct {
	db               *duck.DB
	statements       duck.Statements
	config           *query.Config
	admission        *query.Admission
	serviceInstances string
	servicePoints    string
}

// Query reads one service's measurements, instance IDs and deployments in the same transaction.
func (r *Reader) Query(ctx context.Context, filters storage.ServiceQuery) (*storage.ServiceMetrics, error) {
	if err := r.config.ValidateRange(filters.StartTime, filters.EndTime); err != nil {
		return nil, err
	}

	var result *storage.ServiceMetrics
	err := r.admission.Run(ctx, filters.EndTime, func(ctx context.Context, cutoff time.Time) error {
		window := queryWindow{Window: series.NewWindow(filters.StartTime, filters.EndTime, cutoff, filters.MetricsInterval)}
		start := window.Periods()[0].StartTime

		tx, err := r.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()

		instanceIDs, reporters, err := window.readInstances(ctx, tx, r.serviceInstances, filters.Service)
		if err != nil {
			return err
		}

		args := append(window.Arguments(), filters.Service, filters.Instance, strings.Join(",", filters.Transports...),
			v1.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE, reporters, len(window.Periods())-1, metrics.ScopeName)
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

// Deployments apply to the service even when the chart readings are filtered by instance.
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

func (w *queryWindow) readInstances(ctx context.Context, tx *sql.Tx, statement, service string) ([]string, []map[string]any, error) {
	// The effective start already accounts for retention. Include every instance in the picker.
	args := w.Arguments()[1:]
	args = append(args, service)
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	var (
		ids       []string
		reporters []map[string]any
	)
	seen := make(map[string]bool)
	for rows.Next() {
		var (
			id, namespace string
			last          int64
		)
		if err := rows.Scan(&id, &namespace, &last); err != nil {
			return nil, nil, err
		}

		// The picker lists each ID once, ordered by its newest report across namespaces.
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
		reporters = append(reporters, map[string]any{
			"service_instance_id": id,
			"service_namespace":   namespace,
			"last_bucket":         last,
		})
	}
	return ids, reporters, rows.Err()
}

func (w *queryWindow) readServiceMetrics(rows *sql.Rows, s *storage.ServiceMetrics) error {
	point, err := nextServicePoint(rows)
	if err != nil {
		return err
	}

	periods := w.Periods()
	var filesystems filesystemMounts
	runtime := runtimeInstruments{metrics: s}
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
		case "service":
			point, err = w.readRequests(rows, point, s)
		default:
			point, err = runtime.read(rows, point, w)
		}
		if err != nil {
			return err
		}
	}

	s.Filesystems = filesystems.series(periods)
	s.SQL.Pool, s.Redis.Pool = sqlPools.Metrics(), redisPools.Metrics()
	return nil
}
