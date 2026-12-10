-- $1 through $5 are the retention cutoff, inclusive range bounds, bucket offset and bucket width in nanoseconds.
-- $6 through $10 are the service, instance, transports, resource selector and cumulative temporality.
WITH RECURSIVE profile(metric_name, metric_unit, metric_kind, scope_name, is_monotonic, uses_lookback, series_group) AS (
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
      -- Non-monotonic sums in this profile describe levels only with cumulative temporality.
      AND (p.metric_kind <> 'sum' OR p.is_monotonic OR d.aggregation_temporality = $10::INTEGER)
), in_range AS (
    -- Carry the sequence-generated point ID for payload lookups after row selection.
    SELECT m.id AS point_id, m.stream_identity, m.descriptor_id, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - $2::HUGEINT + $4::HUGEINT) // $5::HUGEINT)::BIGINT AS bucket
    FROM metric_points m
    JOIN matching_descriptors d ON d.id = m.descriptor_id
    WHERE m.event_timestamp_ns BETWEEN $2::UBIGINT AND $3::UBIGINT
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
    WHERE m.event_timestamp_ns >= $1::UBIGINT AND m.event_timestamp_ns < $2::UBIGINT
    GROUP BY m.stream_identity
), filesystem_bucket_points AS (
    -- All measurements in a bucket come from the same reporting instance and device.
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, s.mount_key, s.measurement, s.metric_name
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NOT NULL
    QUALIFY s.source_key = first_value(s.source_key) OVER (
        PARTITION BY s.mount_key, a.bucket ORDER BY a.event_timestamp_ns DESC, s.source_key)
), filesystem_readings AS (
    -- Capacity is a separate instrument. Used and available must come from the same usage sample.
    SELECT * FROM filesystem_bucket_points
    QUALIFY event_timestamp_ns = max(event_timestamp_ns) OVER (PARTITION BY mount_key, bucket, measurement = 'capacity')
), selected_points AS (
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, false AS starts_mount
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL
    QUALIFY s.uses_lookback OR a.event_timestamp_ns = max(a.event_timestamp_ns) OVER (PARTITION BY a.stream_identity, a.bucket)
    UNION ALL
    SELECT point_id, stream_identity, start_timestamp_ns, event_timestamp_ns, bucket,
           row_number() OVER (PARTITION BY mount_key ORDER BY metric_name, stream_identity, event_timestamp_ns, start_timestamp_ns) = 1
    FROM filesystem_readings
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1, false
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
), observations AS (
    SELECT arg_min(point_id, start_timestamp_ns) AS point_id, stream_identity, min(start_timestamp_ns) AS start_timestamp_ns,
           event_timestamp_ns, any_value(bucket) AS bucket, bool_or(starts_mount) AS starts_mount, count(*) > 1 AS ambiguous
    FROM selected_points
    GROUP BY stream_identity, event_timestamp_ns
), readings AS (
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key, s.series_group,
           s.mount_key, s.measurement,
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
           bucket, ambiguous, metric_name, metric_kind, series_group, instance_key, mount_key, measurement,
           point, NULL::DOUBLE AS elapsed_seconds, false AS missing_baseline, starts_mount, event_timestamp_ns AS outcome_timestamp_ns
    FROM histogram_states
    WINDOW bucket_readings AS (PARTITION BY stream_identity, bucket ORDER BY event_timestamp_ns)
    QUALIFY cumulative_histogram IS NULL
        OR cumulative_histogram IS DISTINCT FROM lag(cumulative_histogram) OVER bucket_readings
        OR cumulative_histogram IS DISTINCT FROM lead(cumulative_histogram) OVER bucket_readings
    UNION ALL
    SELECT b.stream_identity, b.start_ns, b.last_reading.end_ns, s.aggregation_temporality,
           b.bucket, false, s.metric_name, s.metric_kind, s.series_group, s.instance_key, NULL, NULL,
           struct_pack(flags := 0::UINTEGER, asInt := NULL::BIGINT, asDouble := NULL::DOUBLE,
                       count := b.last_reading.count - coalesce(b.baseline.count, 0), explicitBounds := b.bounds,
                       bucketCounts := list_transform(b.last_reading.counts,
                                                     lambda count, i: count - coalesce(b.baseline.counts[i], 0))),
           (b.last_reading.end_ns - coalesce(b.baseline.end_ns, b.start_ns))::DOUBLE / 1000000000,
           b.missing_baseline, false, b.outcome_timestamp_ns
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
       coalesce(r.mount_key, 0), coalesce(mountpoint, ''), coalesce(measurement, ''), elapsed_seconds, missing_baseline
FROM service_readings r
LEFT JOIN histogram_attributes h ON h.stream_identity = r.stream_identity
    AND r.outcome_timestamp_ns = h.first_event_ns
LEFT JOIN filesystem_mounts f ON r.starts_mount AND f.mount_key = r.mount_key
ORDER BY series_group, instance_key, r.mount_key, metric_name, r.stream_identity, r.event_timestamp_ns;
