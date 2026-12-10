WITH RECURSIVE parameters AS (
    SELECT ?::UBIGINT AS retention_start, ?::UBIGINT AS start_time, ?::UBIGINT AS last_time,
           ?::HUGEINT AS bucket_offset, ?::HUGEINT AS bucket_width,
           ?::VARCHAR AS service_name, ?::VARCHAR AS instance_id,
           string_split(?::VARCHAR, ',') AS server_transports, ?::JSON AS resource_attributes,
           ?::INTEGER AS cumulative_temporality
), profile(metric_name, metric_unit, metric_kind, scope_name, is_monotonic, uses_lookback, series_group) AS (
    VALUES
        ('http.server.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, 'service'),
        ('rpc.server.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, 'service'),
        ('http.client.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, 'service'),
        ('rpc.client.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, 'service'),
        ('db.client.operation.duration', 's', 'histogram', 'github.com/XSAM/otelsql', false, true, 'service'),
        ('db.sql.connection.open', '', 'gauge', 'github.com/XSAM/otelsql', false, false, 'service'),
        ('db.client.connections.use_time', 'ms', 'histogram', 'github.com/redis/go-redis/extra/redisotel', false, true, 'service'),
        ('db.client.connections.usage', '', 'sum', 'github.com/redis/go-redis/extra/redisotel', false, false, 'service'),
        ('go.memory.used', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, 'runtime'),
        ('go.goroutine.count', '{goroutine}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, 'runtime'),
        ('go.memory.gc.goal', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, 'runtime'),
        ('go.memory.allocations', '{allocation}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', true, true, 'runtime'),
        ('system.filesystem.limit', 'By', 'sum', 'github.com/alexfalkowski/go-service/v3/telemetry/metrics', false, false, 'filesystem'),
        ('system.filesystem.usage', 'By', 'sum', 'github.com/alexfalkowski/go-service/v3/telemetry/metrics', false, false, 'filesystem')
), matching_descriptors AS (
    SELECT d.id, p.metric_name, p.metric_kind, d.aggregation_temporality, p.uses_lookback, p.series_group,
           r.service_instance_id,
           CASE WHEN r.service_instance_id = '' AND p.series_group <> 'service'
                THEN coalesce(r.content->'$.resource.attributes', '[]'::JSON) END AS attributes,
           CASE WHEN r.service_instance_id = '' AND p.series_group <> 'service' THEN r.content->>'$.schemaUrl' END AS schema_url
    FROM metric_descriptors d
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    JOIN profile p USING (metric_name, metric_unit, metric_kind, scope_name, is_monotonic)
    CROSS JOIN parameters q
    WHERE r.service_name = q.service_name
      AND (q.instance_id = '' OR r.service_instance_id = q.instance_id)
      AND (p.metric_name <> 'http.server.request.duration' OR list_contains(q.server_transports, 'http'))
      AND (p.metric_name <> 'rpc.server.call.duration' OR list_contains(q.server_transports, 'grpc'))
      AND NOT EXISTS (
          SELECT 1 FROM json_each(q.resource_attributes) AS required
          WHERE NOT EXISTS (
              SELECT 1 FROM json_each(r.content, '$.resource.attributes') AS actual
              WHERE (actual.value->>'$.key') = required.key
                AND (actual.value->'$.value.stringValue') = required.value))
      -- Non-monotonic sums in this profile describe levels only with cumulative temporality.
      AND (p.metric_kind <> 'sum' OR p.is_monotonic OR d.aggregation_temporality = q.cumulative_temporality)
), in_range AS (
    -- Carry the sequence-generated point ID for payload lookups after row selection.
    SELECT m.id AS point_id, m.stream_identity, m.descriptor_id, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - q.start_time::HUGEINT + q.bucket_offset) // q.bucket_width)::BIGINT AS bucket
    FROM metric_points m
    JOIN matching_descriptors d ON d.id = m.descriptor_id
    CROSS JOIN parameters q
    WHERE m.event_timestamp_ns BETWEEN q.start_time AND q.last_time
), attribute_tree(attributes, path, node) AS (
    -- Attribute maps are unordered, including nested kvlistValue maps. Ordinary arrays retain their indexes.
    SELECT DISTINCT attributes, []::VARCHAR[], attributes
    FROM matching_descriptors WHERE attributes IS NOT NULL AND id IN (SELECT descriptor_id FROM in_range)
    UNION ALL
    SELECT t.attributes, list_append(t.path, coalesce(child.value->>'$.key', child.key)), child.value
    FROM attribute_tree t, LATERAL json_each(t.node) AS child
    WHERE json_type(t.node) IN ('OBJECT', 'ARRAY')
), anonymous_resources AS (
    SELECT attributes, dense_rank() OVER (ORDER BY list(struct_pack(path := path, value := node) ORDER BY path)) AS resource_key
    FROM attribute_tree
    WHERE json_type(node) NOT IN ('OBJECT', 'ARRAY') OR node IN ('{}'::JSON, '[]'::JSON)
    GROUP BY attributes
), descriptors AS (
    SELECT d.*, struct_pack(id := d.service_instance_id, resource := r.resource_key, schema_url := d.schema_url) AS reporter
    FROM matching_descriptors d LEFT JOIN anonymous_resources r USING (attributes)
), runtime_instances AS (
    SELECT reporter, row_number() OVER (ORDER BY reporter) AS instance_key
    FROM (SELECT DISTINCT reporter FROM descriptors
          WHERE series_group = 'runtime' AND id IN (SELECT descriptor_id FROM in_range))
), filesystem_stream_samples AS (
    -- Stream identity includes the attributes, so one in-range sample identifies each stream.
    SELECT a.stream_identity, first(a.point_id) AS point_id
    FROM in_range a JOIN descriptors d ON d.id = a.descriptor_id
    WHERE d.series_group = 'filesystem'
    GROUP BY a.stream_identity
), filesystem_stream_attributes AS (
    SELECT a.stream_identity, d.reporter, d.metric_name,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
               "stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes AS attributes
    FROM filesystem_stream_samples a
    JOIN metric_points m ON m.id = a.point_id
    JOIN descriptors d ON d.id = m.descriptor_id
), filesystem_streams AS (
    SELECT stream_identity, reporter,
           list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.mountpoint')).value.stringValue AS mountpoint,
           coalesce(list_first(list_filter(attributes, lambda a: a.key = 'system.device.name')).value.stringValue, '') AS device,
           CASE WHEN metric_name = 'system.filesystem.limit' THEN 'capacity'
                ELSE list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.state')).value.stringValue
           END AS measurement
    FROM filesystem_stream_attributes
    WHERE mountpoint <> '' AND (metric_name = 'system.filesystem.limit' OR measurement IN ('used', 'free'))
      AND NOT coalesce(list_bool_or(list_transform(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)), false)
), filesystem_mounts AS (
    SELECT mountpoint, row_number() OVER (ORDER BY mountpoint) AS mount_key
    FROM (SELECT DISTINCT mountpoint FROM filesystem_streams)
), selected_filesystem_streams AS (
    SELECT s.stream_identity, m.mount_key, s.measurement,
           dense_rank() OVER (PARTITION BY m.mount_key ORDER BY s.reporter, s.device) AS source_key
    FROM filesystem_streams s JOIN filesystem_mounts m USING (mountpoint)
), streams AS (
    SELECT DISTINCT a.stream_identity, d.metric_name, d.metric_kind, d.aggregation_temporality, d.uses_lookback,
           d.series_group, coalesce(i.instance_key, 0) AS instance_key, f.mount_key, f.source_key, f.measurement
    FROM (SELECT DISTINCT stream_identity, descriptor_id FROM in_range) a
    JOIN descriptors d ON d.id = a.descriptor_id
    LEFT JOIN runtime_instances i ON d.series_group = 'runtime' AND i.reporter = d.reporter
    LEFT JOIN selected_filesystem_streams f ON f.stream_identity = a.stream_identity
    WHERE d.series_group = 'service' OR i.instance_key IS NOT NULL OR f.mount_key IS NOT NULL
), predecessors AS (
    SELECT m.stream_identity, max(m.event_timestamp_ns) AS event_timestamp_ns
    FROM metric_points m
    JOIN streams s ON s.stream_identity = m.stream_identity AND s.uses_lookback
    CROSS JOIN parameters q
    WHERE m.event_timestamp_ns >= q.retention_start AND m.event_timestamp_ns < q.start_time
    GROUP BY m.stream_identity
), filesystem_bucket_points AS (
    -- All measurements in a bucket come from the same reporting instance and device.
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, s.mount_key, s.measurement
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NOT NULL
    QUALIFY s.source_key = first_value(s.source_key) OVER (
        PARTITION BY s.mount_key, a.bucket ORDER BY a.event_timestamp_ns DESC, s.source_key)
), selected_points AS (
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL
    QUALIFY s.uses_lookback OR a.event_timestamp_ns = max(a.event_timestamp_ns) OVER (PARTITION BY a.stream_identity, a.bucket)
    UNION ALL
    -- Capacity is a separate instrument. Used and available must come from the same usage sample.
    SELECT point_id, stream_identity, start_timestamp_ns, event_timestamp_ns, bucket
    FROM filesystem_bucket_points
    QUALIFY event_timestamp_ns = max(event_timestamp_ns) OVER (PARTITION BY mount_key, bucket, measurement = 'capacity')
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
), observations AS (
    SELECT *, count(*) OVER (PARTITION BY stream_identity, event_timestamp_ns) > 1 AS ambiguous
    FROM selected_points
    QUALIFY row_number() OVER (PARTITION BY stream_identity, event_timestamp_ns ORDER BY start_timestamp_ns) = 1
), ordered AS (
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key, s.series_group,
           s.mount_key, s.measurement,
           lag(s.mount_key) OVER instance_rows IS DISTINCT FROM s.mount_key AS starts_mount,
           lag(o.stream_identity) OVER instance_rows IS DISTINCT FROM o.stream_identity AS starts_stream
    FROM observations o JOIN streams s USING (stream_identity)
    WINDOW instance_rows AS (PARTITION BY s.series_group, s.instance_key
        ORDER BY s.mount_key, s.metric_name, o.stream_identity, o.event_timestamp_ns)
), readings AS (
    SELECT o.*, f.mountpoint,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE",
                                       "count":"UBIGINT","explicitBounds":["DOUBLE"],"bucketCounts":["UBIGINT"]}') AS point,
           -- Classify histogram outcomes once per stream.
           CASE WHEN o.starts_stream AND o.metric_kind = 'histogram' THEN
               json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
                   "intValue":"BIGINT","stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes
           END AS attributes
    FROM ordered o
    JOIN metric_points m ON m.id = o.point_id
    LEFT JOIN filesystem_mounts f ON o.starts_mount AND f.mount_key = o.mount_key
), histogram_states AS (
    -- An unchanged cumulative histogram adds elapsed time without adding calls or distribution counts.
    -- Keep both endpoints so Go still sees the full interval and the boundaries of resets and gaps.
    -- Bit 0 is the OTLP no-recorded-value flag.
    SELECT readings.*,
           CASE WHEN metric_kind = 'histogram' AND aggregation_temporality = q.cumulative_temporality
                  AND bucket >= 0 AND NOT ambiguous AND coalesce(point.flags & 1, 0) = 0
                  AND start_timestamp_ns > 0 AND start_timestamp_ns < event_timestamp_ns
                THEN struct_pack(start_ns := start_timestamp_ns, count := coalesce(point.count, 0),
                                 bounds := point.explicitBounds, counts := point.bucketCounts)
           END AS cumulative_histogram
    FROM readings CROSS JOIN parameters q
)
SELECT hex(stream_identity), start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
       bucket, ambiguous, metric_name, metric_kind, instance_key,
       coalesce(point.flags, 0), point.asInt, CASE WHEN isfinite(point.asDouble) THEN point.asDouble END,
       coalesce(point.count, 0), point.explicitBounds, point.bucketCounts,
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'http.response.status_code')).value.intValue, 0),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'rpc.response.status_code')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'status')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'error.type')).value.stringValue, ''),
       coalesce(len(list_filter(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)) > 0, false),
       coalesce(mount_key, 0), coalesce(mountpoint, ''), coalesce(measurement, '')
FROM histogram_states
WINDOW bucket_readings AS (PARTITION BY stream_identity, bucket ORDER BY event_timestamp_ns)
QUALIFY cumulative_histogram IS NULL
    OR cumulative_histogram IS DISTINCT FROM lag(cumulative_histogram) OVER bucket_readings
    OR cumulative_histogram IS DISTINCT FROM lead(cumulative_histogram) OVER bucket_readings
ORDER BY series_group, instance_key, mount_key, metric_name, stream_identity, event_timestamp_ns;
