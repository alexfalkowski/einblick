-- $1 through $5 are the retention cutoff, inclusive range bounds, bucket offset and bucket width in nanoseconds.
-- $6 through $10 are the service, instance, transports, resource selector and cumulative temporality.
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
), matching_descriptors AS (
    SELECT d.id, p.metric_name, p.metric_kind, d.aggregation_temporality, p.uses_lookback, p.series_group, p.pool_measurement,
           r.service_instance_id, r.id AS resource_id
    FROM metric_descriptors d
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    JOIN profile p USING (metric_name, metric_unit, metric_kind, scope_name)
    WHERE r.service_name = $6::VARCHAR
      AND ($7::VARCHAR = '' OR r.service_instance_id = $7::VARCHAR)
      AND (p.metric_name <> 'http.server.request.duration' OR list_contains(string_split($8::VARCHAR, ','), 'http'))
      AND (p.metric_name <> 'rpc.server.call.duration' OR list_contains(string_split($8::VARCHAR, ','), 'grpc'))
      AND NOT EXISTS (
          SELECT 1 FROM json_each($9::JSON) AS required
          WHERE NOT EXISTS (
              SELECT 1 FROM json_each(r.content, '$.resource.attributes') AS actual
              WHERE (actual.value->>'$.key') = required.key
                AND (actual.value->'$.value.stringValue') = required.value))
      -- Pinned pool instruments also export cumulative wait counters as non-monotonic sums.
      AND (p.is_monotonic IS NULL OR p.is_monotonic = d.is_monotonic)
      AND (p.metric_kind <> 'sum' OR d.aggregation_temporality = $10::INTEGER OR (p.uses_lookback AND d.is_monotonic))
), in_range AS MATERIALIZED (
    -- Carry the sequence-generated point ID for payload lookups after row selection.
    SELECT m.id AS point_id, m.stream_identity, m.descriptor_id, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - $2::HUGEINT + $4::HUGEINT) // $5::HUGEINT)::BIGINT AS bucket
    FROM metric_points m
    JOIN matching_descriptors d ON d.id = m.descriptor_id
    WHERE m.event_timestamp_ns BETWEEN $2::UBIGINT AND $3::UBIGINT
), filesystem_predecessors AS (
    -- A mount can change reporter immediately before the range. Include its last
    -- source even when that reporter has stopped exporting.
    SELECT m.stream_identity, max(m.event_timestamp_ns) AS event_timestamp_ns,
           first(m.id) AS point_id, first(m.descriptor_id) AS descriptor_id
    FROM metric_points m JOIN matching_descriptors d ON d.id = m.descriptor_id
    WHERE d.series_group = 'filesystem' AND m.event_timestamp_ns >= $1::UBIGINT AND m.event_timestamp_ns < $2::UBIGINT
    GROUP BY m.stream_identity
), observed_streams AS (
    -- Descriptor row IDs change on every export. One sample identifies the
    -- resource, instrument and attributes shared by the entire logical stream.
    SELECT stream_identity, first(descriptor_id) AS descriptor_id, first(point_id) AS point_id, bool_or(in_range) AS visible
    FROM (
        SELECT stream_identity, descriptor_id, point_id, true AS in_range FROM in_range
        UNION ALL
        SELECT stream_identity, descriptor_id, point_id, false FROM filesystem_predecessors
    )
    GROUP BY stream_identity
), system_stream_attributes AS (
    SELECT a.stream_identity, a.descriptor_id, a.visible, d.metric_name, d.series_group,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
               "stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes AS attributes
    FROM observed_streams a
    JOIN matching_descriptors d ON d.id = a.descriptor_id AND d.series_group IN ('filesystem', 'host')
    JOIN metric_points m ON m.id = a.point_id
), filesystem_streams AS (
    SELECT stream_identity, descriptor_id, visible,
           list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.mountpoint')).value.stringValue AS mountpoint,
           coalesce(list_first(list_filter(attributes, lambda a: a.key = 'system.device.name')).value.stringValue, '') AS device,
           CASE WHEN metric_name = 'system.filesystem.limit' THEN 'capacity'
                ELSE list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.state')).value.stringValue
           END AS measurement
    FROM system_stream_attributes
    WHERE series_group = 'filesystem' AND mountpoint <> '' AND (metric_name = 'system.filesystem.limit' OR measurement IN ('used', 'free'))
      AND NOT coalesce(list_bool_or(list_transform(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)), false)
), host_streams AS (
    SELECT stream_identity,
           CASE
               WHEN metric_name = 'process.cpu.time' AND cpu_mode IN ('user', 'system') THEN 'process'
               WHEN metric_name = 'system.cpu.time' AND cpu_mode IN ('user', 'system', 'other') THEN 'active'
               WHEN metric_name = 'system.cpu.time' AND cpu_mode = 'idle' THEN 'idle'
               WHEN metric_name = 'system.memory.usage' AND memory_state IN ('available', 'free') THEN 'available'
               WHEN metric_name = 'system.network.io' AND direction IN ('receive', 'transmit') THEN direction
           END AS measurement
    FROM (
        SELECT stream_identity, metric_name,
               coalesce(list_first(list_filter(attributes, lambda a: a.key = 'cpu.mode')).value.stringValue,
                        list_first(list_filter(attributes, lambda a: a.key = 'state')).value.stringValue) AS cpu_mode,
               coalesce(list_first(list_filter(attributes, lambda a: a.key = 'system.memory.state')).value.stringValue,
                        list_first(list_filter(attributes, lambda a: a.key = 'state')).value.stringValue) AS memory_state,
               coalesce(list_first(list_filter(attributes, lambda a: a.key = 'network.io.direction')).value.stringValue,
                        list_first(list_filter(attributes, lambda a: a.key = 'direction')).value.stringValue) AS direction
        FROM system_stream_attributes
        WHERE series_group = 'host'
          AND NOT coalesce(list_bool_or(list_transform(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)), false)
    )
    WHERE measurement IS NOT NULL
), filesystem_mounts AS (
    SELECT mountpoint, row_number() OVER (ORDER BY mountpoint) AS mount_key
    FROM (SELECT DISTINCT mountpoint FROM filesystem_streams WHERE visible)
), selected_descriptors AS (
    -- A historical reporter matters only when it can supply a predecessor for a visible mount.
    SELECT d.*, CASE WHEN r.id IS NOT NULL THEN coalesce(r.content->'$.resource.attributes', '[]'::JSON) END AS attributes,
           r.content->>'$.schemaUrl' AS schema_url
    FROM matching_descriptors d
    SEMI JOIN (
        SELECT descriptor_id FROM observed_streams WHERE visible
        UNION ALL
        SELECT descriptor_id FROM filesystem_streams JOIN filesystem_mounts USING (mountpoint) WHERE NOT visible
    ) s ON s.descriptor_id = d.id
    LEFT JOIN metric_resources r ON r.id = d.resource_id AND d.service_instance_id = '' AND d.series_group <> 'service'
), attribute_documents AS (
    SELECT min(id) AS document_id, attributes
    FROM selected_descriptors WHERE attributes IS NOT NULL GROUP BY attributes
), attribute_nodes AS MATERIALIZED (
    SELECT d.document_id, n.id, n.parent, n.key, n.type, n.atom
    FROM attribute_documents d, LATERAL json_tree(d.attributes) n
), attribute_edges AS (
    -- A KeyValue is identified by name regardless of its array position. Ordinary arrays retain their indexes.
    SELECT n.*, coalesce(k.atom->>'$', n.key) AS component
    FROM attribute_nodes n LEFT JOIN attribute_nodes k
        ON k.document_id = n.document_id AND k.parent = n.id AND k.key = 'key' AND k.type = 'VARCHAR'
), attribute_paths(document_id, id, depth, path_key) AS (
    -- At each depth, equal parent paths and components have the same compact key across documents.
    SELECT document_id, id, 0, 0::BIGINT FROM attribute_nodes WHERE parent IS NULL
    UNION ALL
    SELECT c.document_id, c.id, p.depth + 1, dense_rank() OVER (ORDER BY p.path_key, c.component)
    FROM attribute_paths p JOIN attribute_edges c ON c.document_id = p.document_id AND c.parent = p.id
), resource_keys AS (
    -- Order reporters by their canonical attributes so tied mount samples have a stable source.
    SELECT document_id, dense_rank() OVER (ORDER BY list(
        struct_pack(depth := depth, path := path_key, kind := n.type, value := n.atom)
        ORDER BY depth, path_key, n.type, n.atom)) AS resource_key
    FROM attribute_paths p JOIN attribute_nodes n USING (document_id, id)
    GROUP BY document_id
), descriptors AS (
    SELECT d.*, struct_pack(id := d.service_instance_id, resource := k.resource_key, schema_url := d.schema_url) AS reporter
    FROM selected_descriptors d LEFT JOIN attribute_documents a USING (attributes) LEFT JOIN resource_keys k USING (document_id)
), system_instances AS (
    SELECT reporter, row_number() OVER (ORDER BY reporter) AS instance_key
    FROM (SELECT DISTINCT reporter FROM descriptors WHERE series_group IN ('runtime', 'host'))
), selected_filesystem_streams AS (
    SELECT s.stream_identity, m.mount_key, s.measurement,
           dense_rank() OVER (PARTITION BY m.mount_key ORDER BY d.reporter, s.device) AS source_key
    FROM filesystem_streams s JOIN filesystem_mounts m USING (mountpoint) JOIN descriptors d ON d.id = s.descriptor_id
), pool_attributes AS (
    SELECT a.stream_identity, d.reporter, d.pool_measurement,
           CASE WHEN d.series_group = 'sql_pool' THEN 'status' ELSE 'state' END AS state_key,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":"JSON"}]}').attributes AS attributes
    FROM observed_streams a
    JOIN descriptors d ON d.id = a.descriptor_id AND d.pool_measurement IS NOT NULL
    JOIN metric_points m ON m.id = a.point_id
), pool_streams AS (
    -- The connection state distinguishes readings within a pool. The remaining attributes identify the pool.
    SELECT stream_identity,
           CASE WHEN overflow THEN 0 ELSE
               dense_rank() OVER (ORDER BY reporter, coalesce(list_sort(list_filter(attributes, lambda a: a.key <> state_key)), []))
           END AS pool_key,
           CASE WHEN overflow THEN pool_measurement
                WHEN pool_measurement = 'open' AND connection_state = 'idle' THEN 'idle'
                WHEN pool_measurement = 'open' AND connection_state IN ('used', 'inuse') THEN 'in_use'
                ELSE pool_measurement END AS measurement
    FROM (
        SELECT *, list_first(list_filter(attributes, lambda a: a.key = state_key)).value->>'$.stringValue' AS connection_state,
               coalesce(list_bool_or(list_transform(attributes, lambda a:
                   a.key = 'otel.metric.overflow' AND (a.value->>'$.boolValue')::BOOLEAN)), false) AS overflow
        FROM pool_attributes
    )
), streams AS (
    SELECT a.stream_identity, d.metric_name, d.metric_kind, d.aggregation_temporality,
           d.uses_lookback AND p.pool_key IS DISTINCT FROM 0 AS uses_lookback,
           d.series_group, coalesce(i.instance_key, p.pool_key, 0) AS instance_key, f.mount_key, f.source_key,
           coalesce(f.measurement, h.measurement, p.measurement) AS measurement
    FROM observed_streams a
    JOIN descriptors d ON d.id = a.descriptor_id
    LEFT JOIN system_instances i ON d.series_group IN ('runtime', 'host') AND i.reporter = d.reporter
    LEFT JOIN selected_filesystem_streams f ON f.stream_identity = a.stream_identity
    LEFT JOIN host_streams h ON h.stream_identity = a.stream_identity
    LEFT JOIN pool_streams p ON p.stream_identity = a.stream_identity
    WHERE d.series_group IN ('service', 'runtime') OR f.mount_key IS NOT NULL OR h.measurement IS NOT NULL OR p.pool_key IS NOT NULL
), predecessors AS (
    SELECT m.stream_identity, max(m.event_timestamp_ns) AS event_timestamp_ns
    FROM metric_points m
    JOIN streams s ON s.stream_identity = m.stream_identity AND s.uses_lookback
    WHERE m.event_timestamp_ns >= $1::UBIGINT AND m.event_timestamp_ns < $2::UBIGINT
    GROUP BY m.stream_identity
), filesystem_points AS NOT MATERIALIZED (
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, s.mount_key, s.measurement, s.source_key
    FROM in_range a JOIN selected_filesystem_streams s USING (stream_identity)
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1, s.mount_key, s.measurement, s.source_key
    FROM metric_points m JOIN filesystem_predecessors p USING (stream_identity, event_timestamp_ns)
    JOIN selected_filesystem_streams s USING (stream_identity)
), filesystem_bucket_points AS (
    -- All measurements in a bucket come from the same reporting instance and device.
    SELECT * FROM filesystem_points
    QUALIFY source_key = first_value(source_key) OVER (
        PARTITION BY mount_key, bucket ORDER BY event_timestamp_ns DESC, source_key)
), filesystem_latest_samples AS (
    -- Capacity is a separate instrument. Used and available must come from the same usage sample.
    SELECT *, max(event_timestamp_ns) OVER (PARTITION BY mount_key, bucket, measurement = 'capacity') AS latest_ns
    FROM filesystem_bucket_points
), filesystem_readings AS (
    SELECT *,
           min(event_timestamp_ns) FILTER (WHERE measurement = 'capacity') OVER (PARTITION BY mount_key, bucket) AS first_capacity_ns,
           max(event_timestamp_ns) FILTER (WHERE measurement = 'free' AND event_timestamp_ns < latest_ns)
        OVER (PARTITION BY mount_key, bucket) AS prior_free_ns
    FROM filesystem_latest_samples
    QUALIFY event_timestamp_ns = latest_ns OR (measurement = 'free' AND event_timestamp_ns = prior_free_ns)
), filesystem_free_samples AS (
    SELECT mount_key, source_key, stream_identity, event_timestamp_ns,
           min(first_capacity_ns) AS first_capacity_ns, bool_or(bucket >= 0 AND event_timestamp_ns < latest_ns) AS prior_sample
    FROM filesystem_readings WHERE measurement = 'free'
    GROUP BY mount_key, source_key, stream_identity, event_timestamp_ns
), filesystem_skewed_samples AS (
    SELECT f.mount_key, f.source_key, f.stream_identity, f.event_timestamp_ns
    FROM filesystem_free_samples f
    ANTI JOIN filesystem_points c ON c.mount_key = f.mount_key AND c.source_key = f.source_key
        AND c.measurement = 'capacity' AND c.event_timestamp_ns = f.event_timestamp_ns
), filesystem_skewed_intervals AS (
    SELECT mount_key, source_key, min(event_timestamp_ns) AS first_ns, max(event_timestamp_ns) AS last_ns
    FROM filesystem_skewed_samples GROUP BY mount_key, source_key
), filesystem_observation_times AS (
    -- Keep the adjacent collection on either side, including its independently timed counterpart.
    SELECT mount_key, source_key, event_timestamp_ns, bool_or(measurement = 'free') AS has_free,
           bool_or(measurement = 'capacity') AS has_capacity
    FROM (
        SELECT mount_key, source_key, measurement,
               CASE WHEN m.event_timestamp_ns < i.first_ns THEN -1 WHEN m.event_timestamp_ns > i.last_ns THEN 1 ELSE 0 END AS side,
               CASE WHEN m.event_timestamp_ns BETWEEN i.first_ns AND i.last_ns THEN m.event_timestamp_ns END AS in_range_ns,
               unnest(CASE side WHEN -1 THEN max(DISTINCT m.event_timestamp_ns, 2) WHEN 1 THEN min(DISTINCT m.event_timestamp_ns, 2)
                           ELSE [in_range_ns] END) AS event_timestamp_ns
        FROM filesystem_skewed_intervals i JOIN selected_filesystem_streams s USING (mount_key, source_key)
        JOIN metric_points m ON m.stream_identity = s.stream_identity AND m.event_timestamp_ns >= $1::UBIGINT
        WHERE measurement IN ('free', 'capacity')
        GROUP BY mount_key, source_key, measurement, side, in_range_ns
    )
    GROUP BY mount_key, source_key, event_timestamp_ns
), filesystem_neighbors AS (
    SELECT *, max(event_timestamp_ns) FILTER (WHERE has_free) OVER earlier AS prior_free_ns,
           min(event_timestamp_ns) FILTER (WHERE has_free) OVER later AS next_free_ns,
           max(event_timestamp_ns) FILTER (WHERE has_capacity) OVER earlier AS prior_capacity_ns,
           min(event_timestamp_ns) FILTER (WHERE has_capacity) OVER later AS next_capacity_ns
    FROM filesystem_observation_times
    WINDOW earlier AS (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
           later AS (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns ROWS BETWEEN 1 FOLLOWING AND UNBOUNDED FOLLOWING)
), filesystem_nearest AS (
    SELECT *, CASE WHEN has_free AND has_capacity THEN event_timestamp_ns
                   WHEN earlier_ns IS NULL THEN later_ns WHEN later_ns IS NULL THEN earlier_ns
                   WHEN event_timestamp_ns - earlier_ns <= later_ns - event_timestamp_ns THEN earlier_ns ELSE later_ns END AS partner_ns,
           CASE WHEN NOT (has_free AND has_capacity) AND event_timestamp_ns - earlier_ns = later_ns - event_timestamp_ns
                THEN later_ns END AS tied_ns
    FROM (
        SELECT *, CASE WHEN has_free THEN prior_capacity_ns ELSE prior_free_ns END AS earlier_ns,
               CASE WHEN has_free THEN next_capacity_ns ELSE next_free_ns END AS later_ns,
               CASE WHEN has_free THEN least(event_timestamp_ns - prior_free_ns, next_free_ns - event_timestamp_ns)
                    ELSE least(event_timestamp_ns - prior_capacity_ns, next_capacity_ns - event_timestamp_ns) END AS collection_interval_ns
        FROM filesystem_neighbors
    )
), filesystem_pairs AS (
    -- The instruments must choose one another within their local collection midpoints. This keeps a missing
    -- counterpart from pairing with a neighboring collection when the two streams have slightly different gaps.
    -- Two equally close limits can bracket a usage reading only when both choose it over every other reading.
    SELECT f.mount_key, f.source_key, f.event_timestamp_ns, min(c.event_timestamp_ns) AS earliest_ns, max(c.event_timestamp_ns) AS latest_ns
    FROM filesystem_nearest f JOIN filesystem_nearest c ON c.mount_key = f.mount_key AND c.source_key = f.source_key
        AND c.partner_ns = f.event_timestamp_ns AND c.tied_ns IS NULL AND c.event_timestamp_ns IN (f.partner_ns, f.tied_ns)
    WHERE f.has_free AND c.has_capacity AND (c.event_timestamp_ns = f.event_timestamp_ns OR f.tied_ns IS NOT NULL OR (
        f.collection_interval_ns IS NOT NULL AND c.collection_interval_ns IS NOT NULL AND
        2 * abs(f.event_timestamp_ns::HUGEINT - c.event_timestamp_ns) < least(f.collection_interval_ns, c.collection_interval_ns)))
    GROUP BY f.mount_key, f.source_key, f.event_timestamp_ns, f.tied_ns
    HAVING f.tied_ns IS NULL OR count(*) = 2
), filesystem_free_times AS (
    -- A newly arrived free reading may still be waiting for its limit. Keep its level visible.
    SELECT f.*, CASE WHEN k.event_timestamp_ns IS NULL THEN f.event_timestamp_ns ELSE p.earliest_ns END AS earliest_ns,
           CASE WHEN k.event_timestamp_ns IS NULL THEN f.event_timestamp_ns ELSE p.latest_ns END AS latest_ns
    FROM filesystem_free_samples f LEFT JOIN filesystem_skewed_samples k USING (stream_identity, event_timestamp_ns)
    LEFT JOIN filesystem_pairs p ON p.mount_key = k.mount_key AND p.source_key = k.source_key AND p.event_timestamp_ns = k.event_timestamp_ns
), filesystem_usage_intervals AS (
    SELECT mount_key, source_key, min(least(earliest_ns, first_capacity_ns)) AS first_ns, max(latest_ns) AS last_ns
    FROM filesystem_free_times WHERE earliest_ns IS NOT NULL AND latest_ns IS NOT NULL
    GROUP BY mount_key, source_key
), filesystem_capacity_predecessors AS (
    -- Only the last capacity before the earliest selected capacity is needed to establish its period.
    SELECT s.mount_key, s.source_key, max(m.event_timestamp_ns) AS capacity_ns
    FROM selected_filesystem_streams s JOIN filesystem_usage_intervals u USING (mount_key, source_key)
    JOIN metric_points m ON m.stream_identity = s.stream_identity AND m.event_timestamp_ns < u.first_ns
    WHERE s.measurement = 'capacity' AND m.event_timestamp_ns >= $1::UBIGINT
    GROUP BY s.mount_key, s.source_key
), filesystem_capacity_samples AS (
    -- A duplicate, stale or unusable capacity interrupts the preceding capacity period.
    SELECT mount_key, source_key, event_timestamp_ns,
           CASE WHEN count(*) = 1 THEN any_value(bytes) FILTER (
               WHERE bytes >= 0 AND isfinite(bytes) AND (coalesce(point.flags, 0) & 1) = 0) END AS capacity
    FROM (
        SELECT s.mount_key, s.source_key, m.event_timestamp_ns,
               json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point,
               coalesce(point['asInt']::DOUBLE, point['asDouble']) AS bytes
        FROM selected_filesystem_streams s JOIN filesystem_usage_intervals u USING (mount_key, source_key)
        LEFT JOIN filesystem_capacity_predecessors p USING (mount_key, source_key)
        JOIN metric_points m ON m.stream_identity = s.stream_identity
            AND m.event_timestamp_ns BETWEEN coalesce(p.capacity_ns, u.first_ns) AND u.last_ns
        WHERE s.measurement = 'capacity'
    )
    GROUP BY mount_key, source_key, event_timestamp_ns
), filesystem_capacity_changes AS (
    SELECT * FROM filesystem_capacity_samples
    QUALIFY capacity IS DISTINCT FROM lag(capacity) OVER (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns)
), filesystem_free_capacity AS (
    -- Two free-space readings are comparable only during the same known capacity period.
    SELECT f.stream_identity, f.event_timestamp_ns, c.event_timestamp_ns AS capacity_since_ns
    FROM filesystem_free_times f ASOF JOIN filesystem_capacity_changes c
        ON c.mount_key = f.mount_key AND c.source_key = f.source_key AND f.latest_ns >= c.event_timestamp_ns
    WHERE c.capacity IS NOT NULL AND c.event_timestamp_ns <= f.earliest_ns
      -- A resize early in the bucket also invalidates a later two-sample rate.
      AND NOT (f.prior_sample AND c.event_timestamp_ns > coalesce(f.first_capacity_ns, c.event_timestamp_ns))
), selected_points AS (
    -- Interval calculations need their predecessors. Only level measurements select the latest point.
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, false AS prior_sample
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL AND s.uses_lookback
    UNION ALL
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, false
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL AND NOT s.uses_lookback
    -- Connection states share a gauge snapshot. A missing state in its latest collection must stay missing.
    QUALIFY a.event_timestamp_ns = max(a.event_timestamp_ns) OVER (
        PARTITION BY a.bucket, s.series_group, s.instance_key,
            CASE WHEN s.measurement IN ('open', 'idle', 'in_use') AND s.series_group IN ('sql_pool', 'redis_pool')
                 THEN NULL ELSE a.stream_identity END)
    UNION ALL
    SELECT point_id, stream_identity, start_timestamp_ns, event_timestamp_ns, bucket, bucket >= 0 AND event_timestamp_ns < latest_ns
    FROM filesystem_readings
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1, false
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
), counter_streams AS MATERIALIZED (
    -- Partition the counter windows by a small key instead of carrying the stream digest through them.
    SELECT stream_identity, row_number() OVER () AS counter_key
    FROM streams s
    WHERE s.metric_kind = 'sum'
      AND s.uses_lookback AND s.aggregation_temporality = $10::INTEGER
), counter_values AS (
    -- Read counter payloads directly so the range of selected points need not be buffered for this pass.
    SELECT s.counter_key, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - $2::HUGEINT + $4::HUGEINT) // $5::HUGEINT)::BIGINT AS bucket,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point
    FROM metric_points m JOIN counter_streams s USING (stream_identity)
    WHERE m.event_timestamp_ns BETWEEN $2::UBIGINT AND $3::UBIGINT
    UNION ALL
    SELECT s.counter_key, m.start_timestamp_ns, m.event_timestamp_ns, -1,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
    JOIN counter_streams s USING (stream_identity)
), ordered_counters AS (
    SELECT *, lag(struct_pack(asInt := point.asInt, asDouble := point.asDouble)) OVER stream_order AS previous
    FROM counter_values
    WINDOW stream_order AS (PARTITION BY counter_key ORDER BY event_timestamp_ns)
), counter_endpoints AS (
    SELECT counter_key, bucket,
           min(start_timestamp_ns) AS min_start_ns, max(start_timestamp_ns) AS max_start_ns,
           min(event_timestamp_ns) AS first_ns, max(event_timestamp_ns) AS last_ns,
           bool_and(coalesce((coalesce(point.flags, 0) & 1) = 0
                            AND start_timestamp_ns > 0 AND start_timestamp_ns < event_timestamp_ns
                            AND CASE WHEN point.asInt IS NOT NULL THEN
                                   point.asInt >= 0 AND (previous IS NULL OR point.asInt >= previous.asInt)
                                 ELSE isfinite(point.asDouble) AND point.asDouble >= 0
                                    AND (previous IS NULL OR point.asDouble >= previous.asDouble) END, false)) AS usable
    FROM ordered_counters GROUP BY counter_key, bucket
), stable_counter_buckets AS (
    -- Stable cumulative intervals telescope. Keep the first sample for missing-baseline
    -- handling and the last sample of each bucket. A fixed start also makes each collection
    -- timestamp unique under the point key.
    SELECT stream_identity, bucket, last_ns, min(first_ns) OVER by_stream AS first_sample_ns
    FROM counter_endpoints JOIN counter_streams USING (counter_key)
    WINDOW by_stream AS (PARTITION BY counter_key)
    QUALIFY min(min_start_ns) OVER by_stream = max(max_start_ns) OVER by_stream AND bool_and(usable) OVER by_stream
), wait_streams AS (
    SELECT stream_identity, dense_rank() OVER (ORDER BY series_group, instance_key) AS pool_key, measurement = 'waits' AS is_count
    FROM streams WHERE instance_key > 0 AND measurement IN ('waits', 'wait_ms', 'wait_ns')
), wait_points AS MATERIALIZED (
    SELECT w.pool_key, w.is_count, p.event_timestamp_ns, p.bucket
    FROM (
        SELECT stream_identity, event_timestamp_ns, bucket FROM in_range
        UNION ALL
        SELECT m.stream_identity, m.event_timestamp_ns, -1
        FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
    ) p JOIN wait_streams w USING (stream_identity)
), wait_times AS (
    SELECT pool_key, event_timestamp_ns, count(*) FILTER (WHERE is_count) AS counts,
           count(*) FILTER (WHERE NOT is_count) AS durations
    FROM wait_points GROUP BY pool_key, event_timestamp_ns
), wait_neighbors AS (
    -- Exact endpoints pair directly. For independently timestamped instruments, examine the neighboring
    -- observations of the other instrument across exports. A lone observation cannot establish a cadence.
    SELECT t.*, max(event_timestamp_ns) FILTER (WHERE counts > 0) OVER earlier AS earlier_count,
           min(event_timestamp_ns) FILTER (WHERE counts > 0) OVER later AS later_count,
           max(event_timestamp_ns) FILTER (WHERE durations > 0) OVER earlier AS earlier_duration,
           min(event_timestamp_ns) FILTER (WHERE durations > 0) OVER later AS later_duration
    FROM wait_times t SEMI JOIN (
        SELECT pool_key FROM wait_times GROUP BY pool_key
        HAVING count(*) FILTER (WHERE counts > 0) > 1 AND count(*) FILTER (WHERE durations > 0) > 1
           AND bool_or(counts = 0 OR durations = 0)
    ) s USING (pool_key)
    WINDOW earlier AS (PARTITION BY pool_key ORDER BY event_timestamp_ns ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
           later AS (PARTITION BY pool_key ORDER BY event_timestamp_ns ROWS BETWEEN 1 FOLLOWING AND UNBOUNDED FOLLOWING)
), wait_partners AS (
    SELECT pool_key, event_timestamp_ns, is_count, earlier_peer_ns, later_peer_ns,
           CASE WHEN earlier_ns IS NULL THEN later_ns WHEN later_ns IS NULL THEN earlier_ns
                WHEN event_timestamp_ns - earlier_ns < later_ns - event_timestamp_ns THEN earlier_ns
                WHEN event_timestamp_ns - earlier_ns > later_ns - event_timestamp_ns THEN later_ns END AS partner_ns
    FROM (
        SELECT pool_key, event_timestamp_ns, counts = 1 AS is_count,
               CASE WHEN counts = 1 THEN earlier_count ELSE earlier_duration END AS earlier_peer_ns,
               CASE WHEN counts = 1 THEN later_count ELSE later_duration END AS later_peer_ns,
               CASE WHEN counts = 1 THEN earlier_duration ELSE earlier_count END AS earlier_ns,
               CASE WHEN counts = 1 THEN later_duration ELSE later_count END AS later_ns
        FROM wait_neighbors WHERE (counts = 1 AND durations = 0) OR (counts = 0 AND durations = 1)
    )
), wait_candidates AS (
    -- Both endpoints must choose each other uniquely. Tied, duplicated, and unpaired readings stay separate.
    SELECT c.pool_key, c.event_timestamp_ns AS collection_ns, d.event_timestamp_ns AS duration_ns,
           c.earlier_peer_ns AS earlier_count, d.earlier_peer_ns AS earlier_duration,
           c.later_peer_ns AS later_count, d.later_peer_ns AS later_duration
    FROM wait_partners c JOIN wait_partners d ON d.pool_key = c.pool_key AND d.event_timestamp_ns = c.partner_ns
        AND d.partner_ns = c.event_timestamp_ns
    WHERE c.is_count AND NOT d.is_count
), skewed_collections AS (
    -- A lone count and duration can belong to different incomplete snapshots. Confirm the pairing
    -- with a neighboring pair that is consecutive in both instruments, independent of export packaging.
    SELECT pool_key, collection_ns, duration_ns FROM wait_candidates
    WINDOW by_pool AS (PARTITION BY pool_key ORDER BY collection_ns)
    QUALIFY (lag(collection_ns) OVER by_pool = earlier_count AND lag(duration_ns) OVER by_pool = earlier_duration)
         OR (lead(collection_ns) OVER by_pool = later_count AND lead(duration_ns) OVER by_pool = later_duration)
), unmatched_collections AS (
    SELECT p.pool_key FROM wait_points p LEFT JOIN skewed_collections c
        ON c.pool_key = p.pool_key AND NOT p.is_count AND c.duration_ns = p.event_timestamp_ns
    GROUP BY p.pool_key, p.bucket, coalesce(c.collection_ns, p.event_timestamp_ns)
    HAVING count(*) <> 2 OR count(*) FILTER (WHERE is_count) <> 1
), paired_pools AS (
    -- Compress a pair only if both full series are stable and every collection has both operands.
    SELECT w.pool_key FROM wait_streams w
    LEFT JOIN (SELECT DISTINCT stream_identity FROM stable_counter_buckets) b USING (stream_identity)
    ANTI JOIN unmatched_collections u ON u.pool_key = w.pool_key
    GROUP BY w.pool_key HAVING count(*) = 2 AND count(b.stream_identity) = 2 AND count(*) FILTER (WHERE w.is_count) = 1
), compact_counter_buckets AS (
    SELECT b.* FROM stable_counter_buckets b LEFT JOIN wait_streams w USING (stream_identity)
    LEFT JOIN paired_pools p USING (pool_key)
    WHERE w.pool_key IS NULL OR p.pool_key IS NOT NULL
), pool_wait_collections AS (
    SELECT w.stream_identity, c.duration_ns AS event_timestamp_ns, c.collection_ns
    FROM skewed_collections c JOIN wait_streams w USING (pool_key) WHERE NOT w.is_count
), observations AS (
    SELECT arg_min(point_id, start_timestamp_ns) AS point_id, stream_identity, min(start_timestamp_ns) AS start_timestamp_ns,
           event_timestamp_ns, any_value(bucket) AS bucket, bool_or(prior_sample) AS prior_sample, count(*) > 1 AS ambiguous
    FROM selected_points p
    ANTI JOIN compact_counter_buckets b ON p.stream_identity = b.stream_identity AND p.bucket = b.bucket
        AND p.event_timestamp_ns <> b.last_ns AND p.event_timestamp_ns <> b.first_sample_ns
    GROUP BY stream_identity, event_timestamp_ns
), readings AS (
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key, s.series_group,
           s.mount_key, s.source_key, CASE WHEN o.prior_sample THEN 'prior_' || s.measurement ELSE s.measurement END AS measurement,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE",
                                       "count":"UBIGINT","explicitBounds":["DOUBLE"],"bucketCounts":["UBIGINT"]}') AS point
    FROM observations o
    JOIN streams s USING (stream_identity)
    JOIN metric_points m ON m.id = o.point_id
), histogram_streams AS (
    -- A reset anywhere in the selected readings rules out endpoint subtraction for the stream.
    SELECT stream_identity, min(event_timestamp_ns) AS first_event_ns, arg_min(point_id, event_timestamp_ns) AS first_point_id,
           min(start_timestamp_ns) = max(start_timestamp_ns) AS fixed_start
    FROM readings WHERE metric_kind = 'histogram'
    GROUP BY stream_identity
), histogram_attributes AS (
    -- Classify outcomes from the first observation, including a retained predecessor.
    SELECT h.stream_identity, h.first_event_ns,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
               "intValue":"BIGINT","stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes AS attributes
    FROM histogram_streams h JOIN metric_points m ON m.id = h.first_point_id
), cumulative_readings AS (
    SELECT stream_identity, bucket, start_timestamp_ns, event_timestamp_ns, ambiguous, point,
           coalesce(point.count, 0) AS sample_count,
           lag(coalesce(point.count, 0)) OVER stream_readings AS previous_count,
           lag(coalesce(point.explicitBounds, []::DOUBLE[])) OVER stream_readings AS previous_bounds,
           lag(point.bucketCounts) OVER stream_readings AS previous_counts
    FROM readings JOIN histogram_streams h USING (stream_identity)
    WHERE h.fixed_start AND metric_kind = 'histogram' AND aggregation_temporality = $10::INTEGER
    WINDOW stream_readings AS (PARTITION BY stream_identity ORDER BY event_timestamp_ns)
), histogram_endpoints AS (
    -- Differences telescope over a single cumulative sequence with nondecreasing counts and fixed bounds.
    SELECT stream_identity, bucket, min(start_timestamp_ns) AS start_ns,
           arg_min(struct_pack(end_ns := event_timestamp_ns, count := sample_count, counts := point.bucketCounts),
                   event_timestamp_ns) AS first_reading,
           arg_max(struct_pack(end_ns := event_timestamp_ns, count := sample_count, counts := point.bucketCounts),
                   event_timestamp_ns) AS last_reading,
           any_value(point.explicitBounds) AS bounds,
           bool_and(coalesce(NOT ambiguous AND (coalesce(point.flags, 0) & 1) = 0 AND start_timestamp_ns > 0
                    AND start_timestamp_ns < event_timestamp_ns AND len(point.bucketCounts) > 0
                    AND (previous_count IS NULL OR
                        (sample_count >= previous_count
                         AND coalesce(point.explicitBounds, []::DOUBLE[]) = previous_bounds
                         AND len(point.bucketCounts) = len(previous_counts)
                         AND list_bool_and(list_transform(point.bucketCounts, lambda count, i: count >= previous_counts[i])))), false)) AS can_aggregate
    FROM cumulative_readings
    GROUP BY stream_identity, bucket
), histogram_baselines AS (
    SELECT *, lag(last_reading) OVER stream_buckets AS previous_reading
    FROM histogram_endpoints
    WINDOW stream_buckets AS (PARTITION BY stream_identity ORDER BY bucket)
    QUALIFY bool_and(can_aggregate) OVER (PARTITION BY stream_identity)
), histogram_buckets AS (
    -- Before the retention boundary, a collection without a retained predecessor has unknown coverage.
    SELECT b.*,
           -- Only the first visible summary carries the outcome from the first observation.
           CASE WHEN previous_reading IS NULL THEN first_reading.end_ns
                WHEN previous_reading.end_ns < $2::UBIGINT THEN previous_reading.end_ns END AS outcome_timestamp_ns,
           previous_reading IS NULL AND start_ns < $1::UBIGINT AS missing_baseline,
           coalesce(previous_reading, CASE WHEN start_ns < $1::UBIGINT THEN first_reading END) AS baseline
    FROM histogram_baselines b
    WHERE bucket >= 0
), histogram_states AS (
    -- An unchanged cumulative histogram adds elapsed time without adding calls or distribution counts.
    -- Keep both endpoints so Go still sees the full interval and the boundaries of resets and gaps.
    -- Bit 0 is the OTLP no-recorded-value flag.
    SELECT readings.*,
           CASE WHEN metric_kind = 'histogram' AND aggregation_temporality = $10::INTEGER
                  AND bucket >= 0 AND NOT ambiguous AND coalesce(point.flags & 1, 0) = 0
                  AND start_timestamp_ns > 0 AND start_timestamp_ns < event_timestamp_ns
                THEN struct_pack(start_ns := start_timestamp_ns, count := coalesce(point.count, 0),
                                 bounds := point.explicitBounds, counts := point.bucketCounts)
           END AS cumulative_histogram
    FROM readings
    ANTI JOIN histogram_buckets USING (stream_identity)
), service_readings AS (
    SELECT stream_identity, start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
           bucket, ambiguous, metric_name, metric_kind, series_group, instance_key, mount_key, source_key, measurement,
           point, NULL::DOUBLE AS elapsed_seconds, false AS missing_baseline, event_timestamp_ns AS outcome_timestamp_ns
    FROM histogram_states
    WINDOW bucket_readings AS (PARTITION BY stream_identity, bucket ORDER BY event_timestamp_ns)
    QUALIFY cumulative_histogram IS NULL
        OR cumulative_histogram IS DISTINCT FROM lag(cumulative_histogram) OVER bucket_readings
        OR cumulative_histogram IS DISTINCT FROM lead(cumulative_histogram) OVER bucket_readings
    UNION ALL
    SELECT b.stream_identity, b.start_ns, b.last_reading.end_ns, s.aggregation_temporality,
           b.bucket, false, s.metric_name, s.metric_kind, s.series_group, s.instance_key, NULL, NULL, NULL,
           struct_pack(flags := 0::UINTEGER, asInt := NULL::BIGINT, asDouble := NULL::DOUBLE,
                       count := b.last_reading.count - coalesce(b.baseline.count, 0), explicitBounds := b.bounds,
                       bucketCounts := list_transform(b.last_reading.counts,
                                                     lambda count, i: count - coalesce(b.baseline.counts[i], 0))),
           (b.last_reading.end_ns - coalesce(b.baseline.end_ns, b.start_ns))::DOUBLE / 1000000000,
           b.missing_baseline, b.outcome_timestamp_ns
    FROM histogram_buckets b JOIN streams s USING (stream_identity)
)
SELECT hex(r.stream_identity), start_timestamp_ns, r.event_timestamp_ns, aggregation_temporality,
       bucket, ambiguous, metric_name, metric_kind, instance_key,
       coalesce(point.flags, 0), point.asInt, CASE WHEN isfinite(point.asDouble) THEN point.asDouble END,
       coalesce(point.count, 0), point.explicitBounds, point.bucketCounts,
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'http.response.status_code')).value.intValue, 0),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'rpc.response.status_code')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'status')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'error.type')).value.stringValue, ''),
       coalesce(len(list_filter(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)) > 0, false),
       coalesce(r.mount_key, 0), coalesce(r.source_key, 0), coalesce(mountpoint, ''), coalesce(measurement, ''), r.series_group,
       elapsed_seconds, missing_baseline, coalesce(c.capacity_since_ns, 0), coalesce(w.collection_ns, r.event_timestamp_ns)
FROM service_readings r
LEFT JOIN histogram_attributes h ON h.stream_identity = r.stream_identity
    AND r.outcome_timestamp_ns = h.first_event_ns
LEFT JOIN filesystem_mounts f ON f.mount_key = r.mount_key
LEFT JOIN filesystem_free_capacity c ON c.stream_identity = r.stream_identity AND c.event_timestamp_ns = r.event_timestamp_ns
LEFT JOIN pool_wait_collections w ON w.stream_identity = r.stream_identity AND w.event_timestamp_ns = r.event_timestamp_ns
-- Apply unattributable pool observations (key zero) after aggregating the named pools.
ORDER BY series_group, nullif(instance_key, 0) NULLS LAST, r.mount_key, metric_name, measurement, r.stream_identity, r.event_timestamp_ns;
