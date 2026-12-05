WITH parameters AS (
    SELECT ?::UBIGINT AS retention_start, ?::UBIGINT AS start_time, ?::UBIGINT AS last_time,
           ?::HUGEINT AS bucket_offset, ?::HUGEINT AS bucket_width,
           ?::VARCHAR AS service_name, ?::VARCHAR AS instance_id,
           string_split(?::VARCHAR, ',') AS server_transports, ?::JSON AS resource_attributes,
           ?::INTEGER AS cumulative_temporality, ?::BIGINT AS result_probe_size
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
), descriptors AS (
    SELECT d.id, p.metric_name, p.metric_kind, d.aggregation_temporality, p.uses_lookback, p.series_group,
           r.service_instance_id, s.resource_id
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
    SELECT m.stream_identity, m.descriptor_id, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - q.start_time::HUGEINT + q.bucket_offset) // q.bucket_width)::BIGINT AS bucket
    FROM metric_points m
    JOIN descriptors d ON d.id = m.descriptor_id
    CROSS JOIN parameters q
    WHERE m.event_timestamp_ns BETWEEN q.start_time AND q.last_time
), runtime_instances AS (
    SELECT service_instance_id, row_number() OVER (ORDER BY service_instance_id) AS instance_key
    FROM (SELECT DISTINCT service_instance_id FROM descriptors
          WHERE series_group = 'runtime' AND id IN (SELECT descriptor_id FROM in_range))
    QUALIFY instance_key <= (SELECT result_probe_size FROM parameters)
), filesystem_stream_samples AS (
    -- Stream identity includes the attributes, so one in-range sample identifies each stream.
    SELECT a.stream_identity, a.descriptor_id,
           first(struct_pack(start_ns := a.start_timestamp_ns, event_ns := a.event_timestamp_ns)) AS sample
    FROM in_range a JOIN descriptors d ON d.id = a.descriptor_id
    WHERE d.series_group = 'filesystem'
    GROUP BY a.stream_identity, a.descriptor_id
), filesystem_stream_attributes AS (
    SELECT a.stream_identity, d.service_instance_id, d.metric_name,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
               "stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes AS attributes
    FROM filesystem_stream_samples a
    JOIN descriptors d ON d.id = a.descriptor_id
    JOIN metric_points m ON m.stream_identity = a.stream_identity AND m.start_timestamp_ns = a.sample.start_ns
        AND m.event_timestamp_ns = a.sample.event_ns
), filesystem_streams AS (
    SELECT stream_identity, service_instance_id,
           list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.mountpoint')).value.stringValue AS mountpoint,
           coalesce(list_first(list_filter(attributes, lambda a: a.key = 'system.device.name')).value.stringValue, '') AS device,
           CASE WHEN metric_name = 'system.filesystem.limit' THEN 'capacity'
                ELSE list_first(list_filter(attributes, lambda a: a.key = 'system.filesystem.state')).value.stringValue
           END AS measurement
    FROM filesystem_stream_attributes
    WHERE mountpoint <> '' AND (metric_name = 'system.filesystem.limit' OR measurement IN ('used', 'free'))
      AND NOT coalesce(list_bool_or(list_transform(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)), false)
), filesystem_mount_order AS (
    SELECT *, row_number() OVER (PARTITION BY service_instance_id ORDER BY mountpoint) AS mount_index
    FROM (SELECT DISTINCT service_instance_id, mountpoint FROM filesystem_streams)
), filesystem_mount_page AS (
    -- Admit one mount per instance before admitting additional mounts. Read an extra pair to detect truncation.
    SELECT * FROM filesystem_mount_order
    ORDER BY mount_index, service_instance_id
    LIMIT (SELECT result_probe_size FROM parameters)
), filesystem_mounts AS (
    SELECT *, row_number() OVER (ORDER BY mount_index, service_instance_id) AS mount_key,
           dense_rank() OVER (ORDER BY service_instance_id) AS instance_key
    FROM filesystem_mount_page
), selected_mounts AS (
    SELECT *, max(mount_key) OVER () = (SELECT result_probe_size FROM parameters) AS has_more_mounts
    FROM filesystem_mounts
    QUALIFY mount_key < (SELECT result_probe_size FROM parameters)
), displayed_instances AS (
    SELECT service_instance_id FROM runtime_instances
    WHERE instance_key < (SELECT result_probe_size FROM parameters)
    UNION
    SELECT service_instance_id FROM selected_mounts
), instance_resources AS (
    SELECT d.service_instance_id, d.resource_id, max(a.event_timestamp_ns) AS latest_sample_ns
    FROM in_range a
    JOIN descriptors d ON d.id = a.descriptor_id
    JOIN displayed_instances i ON i.service_instance_id = d.service_instance_id
    WHERE d.service_instance_id <> ''
    GROUP BY d.service_instance_id, d.resource_id
), instance_attributes AS (
    SELECT i.*, json_transform(r.content, '{"resource":{"attributes":[{"key":"VARCHAR","value":{
                   "stringValue":"VARCHAR"}}]}}').resource.attributes AS attributes
    FROM instance_resources i JOIN metric_resources r ON r.id = i.resource_id
), instance_names AS (
    SELECT service_instance_id,
           arg_max(nullif(list_first(list_filter(attributes, lambda a: a.key = 'k8s.pod.name')).value.stringValue, ''),
                   struct_pack(latest_sample_ns := latest_sample_ns, resource_id := resource_id)) AS pod_name,
           arg_max(nullif(list_first(list_filter(attributes, lambda a: a.key = 'host.name')).value.stringValue, ''),
                   struct_pack(latest_sample_ns := latest_sample_ns, resource_id := resource_id)) AS host_name
    FROM instance_attributes
    GROUP BY service_instance_id
), selected_filesystem_streams AS (
    SELECT s.stream_identity, m.instance_key, m.mount_key, s.measurement,
           dense_rank() OVER (PARTITION BY m.mount_key ORDER BY s.device) AS device_key
    FROM filesystem_streams s JOIN selected_mounts m USING (service_instance_id, mountpoint)
), streams AS (
    SELECT DISTINCT a.stream_identity, d.metric_name, d.metric_kind, d.aggregation_temporality, d.uses_lookback,
           d.series_group, coalesce(f.instance_key, i.instance_key, 0) AS instance_key,
           f.mount_key, f.device_key, f.measurement
    FROM (SELECT DISTINCT stream_identity, descriptor_id FROM in_range) a
    JOIN descriptors d ON d.id = a.descriptor_id
    LEFT JOIN runtime_instances i ON d.series_group = 'runtime' AND i.service_instance_id = d.service_instance_id
    LEFT JOIN selected_filesystem_streams f ON f.stream_identity = a.stream_identity
    WHERE d.series_group = 'service' OR i.instance_key IS NOT NULL OR f.mount_key IS NOT NULL
), predecessors AS (
    SELECT m.stream_identity, max(m.event_timestamp_ns) AS event_timestamp_ns
    FROM metric_points m
    JOIN streams s ON s.stream_identity = m.stream_identity AND s.uses_lookback
    CROSS JOIN parameters q
    WHERE m.event_timestamp_ns >= q.retention_start AND m.event_timestamp_ns < q.start_time
    GROUP BY m.stream_identity
), selected_points AS (
    SELECT a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket
    FROM in_range a JOIN streams s USING (stream_identity)
    QUALIFY s.uses_lookback OR a.event_timestamp_ns = max(a.event_timestamp_ns) OVER (PARTITION BY a.stream_identity, a.bucket)
    UNION ALL
    SELECT m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
), observations AS (
    SELECT *, count(*) OVER (PARTITION BY stream_identity, event_timestamp_ns) > 1 AS ambiguous
    FROM selected_points
    QUALIFY row_number() OVER (PARTITION BY stream_identity, event_timestamp_ns ORDER BY start_timestamp_ns) = 1
), ordered AS (
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key, s.series_group,
           s.mount_key, s.device_key, s.measurement,
           row_number() OVER instance_rows AS instance_row,
           lag(s.metric_name) OVER instance_rows IS DISTINCT FROM s.metric_name AS starts_instrument,
           lag(s.mount_key) OVER instance_rows IS DISTINCT FROM s.mount_key AS starts_mount,
           lag(o.stream_identity) OVER instance_rows IS DISTINCT FROM o.stream_identity AS starts_stream
    FROM observations o JOIN streams s USING (stream_identity)
    WINDOW instance_rows AS (PARTITION BY s.series_group, s.instance_key
        ORDER BY s.mount_key, s.metric_name, o.stream_identity, o.event_timestamp_ns)
), readings AS (
    SELECT o.*, coalesce(i.service_instance_id, CASE WHEN o.instance_row = 1 THEN f.service_instance_id END, '') AS service_instance_id,
           f.mountpoint, f.has_more_mounts,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE",
                                       "count":"UBIGINT","explicitBounds":["DOUBLE"],"bucketCounts":["UBIGINT"]}') AS point,
           -- Classify histogram outcomes once per stream.
           CASE WHEN o.starts_stream AND o.metric_kind = 'histogram' THEN
               json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
                   "intValue":"BIGINT","stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes
           END AS attributes
    FROM ordered o
    JOIN metric_points m USING (stream_identity, start_timestamp_ns, event_timestamp_ns)
    LEFT JOIN runtime_instances i ON o.series_group = 'runtime' AND o.starts_instrument AND i.instance_key = o.instance_key
    LEFT JOIN selected_mounts f ON o.starts_mount AND f.mount_key = o.mount_key
)
SELECT hex(stream_identity), start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
       bucket, ambiguous, metric_name, metric_kind, instance_key, service_instance_id,
       coalesce(n.pod_name, ''), coalesce(n.host_name, ''),
       coalesce(point.flags, 0), point.asInt, point.asDouble, coalesce(point.count, 0), point.explicitBounds, point.bucketCounts,
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'http.response.status_code')).value.intValue, 0),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'rpc.response.status_code')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'status')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'error.type')).value.stringValue, ''),
       coalesce(len(list_filter(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)) > 0, false),
       coalesce(mount_key, 0), coalesce(device_key, 0), coalesce(mountpoint, ''), coalesce(measurement, ''),
       coalesce(has_more_mounts, false)
FROM readings r LEFT JOIN instance_names n USING (service_instance_id)
ORDER BY series_group, instance_key, mount_key, metric_name, stream_identity, event_timestamp_ns;
