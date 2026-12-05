WITH parameters AS (
    SELECT ?::UBIGINT AS retention_start, ?::UBIGINT AS start_time, ?::UBIGINT AS last_time,
           ?::HUGEINT AS bucket_offset, ?::HUGEINT AS bucket_width,
           ?::VARCHAR AS service_name, ?::VARCHAR AS instance_id,
           ?::BOOLEAN AS include_http, ?::BOOLEAN AS include_grpc, ?::JSON AS resource_attributes,
           ?::INTEGER AS cumulative_temporality
), profile(metric_name, metric_unit, metric_kind, scope_name, is_monotonic, uses_lookback, by_instance) AS (
    VALUES
        ('http.server.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, false),
        ('rpc.server.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, false),
        ('http.client.request.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp', false, true, false),
        ('rpc.client.call.duration', 's', 'histogram', 'go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc', false, true, false),
        ('db.client.operation.duration', 's', 'histogram', 'github.com/XSAM/otelsql', false, true, false),
        ('db.sql.connection.open', '', 'gauge', 'github.com/XSAM/otelsql', false, false, false),
        ('db.client.connections.use_time', 'ms', 'histogram', 'github.com/redis/go-redis/extra/redisotel', false, true, false),
        ('db.client.connections.usage', '', 'sum', 'github.com/redis/go-redis/extra/redisotel', false, false, false),
        ('go.memory.used', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, true),
        ('go.goroutine.count', '{goroutine}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, true),
        ('go.memory.gc.goal', 'By', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', false, false, true),
        ('go.memory.allocations', '{allocation}', 'sum', 'go.opentelemetry.io/contrib/instrumentation/runtime', true, true, true)
), descriptors AS (
    SELECT d.id, p.metric_name, p.metric_kind, d.aggregation_temporality, p.uses_lookback, p.by_instance, r.service_instance_id
    FROM metric_descriptors d
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    JOIN profile p USING (metric_name, metric_unit, metric_kind, scope_name, is_monotonic)
    CROSS JOIN parameters q
    WHERE r.service_name = q.service_name
      AND (q.instance_id = '' OR r.service_instance_id = q.instance_id)
      AND (q.include_http OR p.metric_name <> 'http.server.request.duration')
      AND (q.include_grpc OR p.metric_name <> 'rpc.server.call.duration')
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
), instance_names AS (
    SELECT DISTINCT service_instance_id
    FROM descriptors
    WHERE by_instance AND id IN (SELECT descriptor_id FROM in_range)
    ORDER BY service_instance_id LIMIT ?
), instances AS (
    SELECT service_instance_id, row_number() OVER (ORDER BY service_instance_id) AS instance_key
    FROM instance_names
), streams AS (
    SELECT DISTINCT a.stream_identity, d.metric_name, d.metric_kind, d.aggregation_temporality, d.uses_lookback,
           coalesce(i.instance_key, 0) AS instance_key
    FROM (SELECT DISTINCT stream_identity, descriptor_id FROM in_range) a
    JOIN descriptors d ON d.id = a.descriptor_id
    LEFT JOIN instances i ON d.by_instance AND i.service_instance_id = d.service_instance_id
    WHERE NOT d.by_instance OR i.instance_key IS NOT NULL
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
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key,
           row_number() OVER instrument_group AS group_row,
           lag(o.stream_identity) OVER instrument_group IS DISTINCT FROM o.stream_identity AS starts_stream
    FROM observations o JOIN streams s USING (stream_identity)
    WINDOW instrument_group AS (PARTITION BY s.metric_name, s.instance_key ORDER BY o.stream_identity, o.event_timestamp_ns)
), readings AS (
    SELECT o.*, coalesce(i.service_instance_id, '') AS service_instance_id,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE",
                                       "count":"UBIGINT","explicitBounds":["DOUBLE"],"bucketCounts":["UBIGINT"]}') AS point,
           -- Stream identity includes the point attributes. Classify the outcome on its first reading.
           CASE WHEN o.starts_stream AND o.metric_kind = 'histogram' THEN
               json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":{
                   "intValue":"BIGINT","stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').attributes
           END AS attributes
    FROM ordered o
    JOIN metric_points m USING (stream_identity, start_timestamp_ns, event_timestamp_ns)
    LEFT JOIN instances i ON o.group_row = 1 AND i.instance_key = o.instance_key
)
SELECT hex(stream_identity), start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
       bucket, ambiguous, metric_name, metric_kind, instance_key, service_instance_id,
       coalesce(point.flags, 0), point.asInt, point.asDouble, coalesce(point.count, 0), point.explicitBounds, point.bucketCounts,
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'http.response.status_code')).value.intValue, 0),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'rpc.response.status_code')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'status')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'error.type')).value.stringValue, ''),
       coalesce(len(list_filter(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)) > 0, false)
FROM readings
ORDER BY metric_name, instance_key, stream_identity, event_timestamp_ns;
