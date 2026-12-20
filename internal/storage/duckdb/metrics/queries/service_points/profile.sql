-- $1 through $5 are the retention cutoff, inclusive range bounds, bucket offset and bucket width in nanoseconds.
-- $6 through $10 are the service, instance, transports, resource selector and cumulative temporality.
-- $11 and $12 pair the picker's instance IDs with their last buckets. $13 is the window's last bucket.
WITH RECURSIVE profile(metric_name, metric_unit, metric_kind, scope_name, is_monotonic, uses_lookback, series_group, pool_measurement) AS (
    VALUES
        ('http.server.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, 'service', NULL),
        ('rpc.server.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, 'service', NULL),
        ('http.client.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, 'service', NULL),
        ('rpc.client.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, 'service', NULL),
        ('db.client.operation.duration', 's', 'histogram', 'github.com/XSAM/otelsql', false, true, 'service', NULL),
        ('db.client.connections.use_time', 'ms', 'histogram', 'github.com/redis/go-redis/extra/redisotel', false, true, 'service', NULL),
        ('go.memory.used', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, 'runtime', NULL),
        ('go.goroutine.count', '{goroutine}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, 'runtime', NULL),
        ('go.memory.allocations', '{allocation}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', true, true, 'runtime', NULL),
        ('go.memory.allocated', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', true, true, 'runtime', NULL),
        ('go.memory.gc.pause.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, true, 'runtime', NULL),
        ('process.cpu.time', 's', 'sum', 'go.opentelemetry.io/contrib/instrumentation/host', true, true, 'host', NULL),
        ('system.cpu.time', 's', 'sum', 'go.opentelemetry.io/contrib/instrumentation/host', true, true, 'host', NULL),
        ('system.memory.usage', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/host', false, false, 'host', NULL),
        ('system.network.io', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/host', true, true, 'host', NULL),
        ('system.filesystem.limit', 'By', 'sum', 'github.com/alexfalkowski/go-service/v3/telemetry/metrics', false, false, 'filesystem', NULL),
        ('system.filesystem.usage', 'By', 'sum', 'github.com/alexfalkowski/go-service/v3/telemetry/metrics', false, false, 'filesystem', NULL),
        ('db.sql.connection.open', '', 'gauge', 'github.com/XSAM/otelsql', NULL, false, 'sql_pool', 'open'),
        ('db.sql.connection.max_open', '', 'gauge', 'github.com/XSAM/otelsql', NULL, false, 'sql_pool', 'limit'),
        ('db.sql.connection.wait', '', 'sum', 'github.com/XSAM/otelsql', NULL, true, 'sql_pool', 'waits'),
        ('db.sql.connection.wait_duration', 'ms', 'sum', 'github.com/XSAM/otelsql', NULL, true, 'sql_pool', 'wait_ms'),
        ('db.client.connections.usage', '', 'sum', 'github.com/redis/go-redis/extra/redisotel', NULL, false, 'redis_pool', 'open'),
        ('db.client.connections.waits', '', 'sum', 'github.com/redis/go-redis/extra/redisotel', NULL, true, 'redis_pool', 'waits'),
        ('db.client.connections.waits_duration', 'ns', 'sum', 'github.com/redis/go-redis/extra/redisotel', NULL, true, 'redis_pool', 'wait_ns'),
        ('db.client.connections.timeouts', '', 'sum', 'github.com/redis/go-redis/extra/redisotel', NULL, true, 'redis_pool', 'timeouts')
),
