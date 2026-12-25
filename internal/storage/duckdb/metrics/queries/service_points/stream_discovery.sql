matching_descriptors AS (
    SELECT d.id, p.metric_name, p.metric_kind, d.aggregation_temporality, p.uses_lookback, p.series_group, p.pool_measurement,
           r.id AS resource_id
    FROM metric_descriptors d
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    JOIN profile p USING (metric_name, metric_unit, metric_kind, scope_name)
    WHERE r.service_name = $6::VARCHAR
      AND ($7::VARCHAR = '' OR r.service_instance_id = $7::VARCHAR)
      AND (p.metric_name <> 'http.server.request.duration' OR list_contains(string_split($8::VARCHAR, ','), 'http'))
      AND (p.metric_name <> 'rpc.server.call.duration' OR list_contains(string_split($8::VARCHAR, ','), 'grpc'))
      -- Pinned pool instruments also export cumulative wait counters as non-monotonic sums.
      AND (p.is_monotonic IS NULL OR p.is_monotonic = d.is_monotonic)
      AND (p.metric_kind <> 'sum' OR d.aggregation_temporality = $9::INTEGER OR (p.uses_lookback AND d.is_monotonic))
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
), missing_request_streams AS (
    -- A narrower selection can omit an established outcome entirely. Only count
    -- it for instruments that still have readings in this selection.
    SELECT m.stream_identity, first(m.descriptor_id) AS descriptor_id
    FROM metric_points m JOIN matching_descriptors d ON d.id = m.descriptor_id
    SEMI JOIN (
        SELECT d.metric_name FROM observed_streams s JOIN matching_descriptors d ON d.id = s.descriptor_id
        WHERE d.series_group = 'service'
    ) requests USING (metric_name)
    ANTI JOIN observed_streams s ON s.stream_identity = m.stream_identity
    WHERE m.event_timestamp_ns >= $1::UBIGINT AND m.event_timestamp_ns < $2::UBIGINT
    GROUP BY m.stream_identity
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
), observed_descriptors AS (
    -- Resolve the reporters of visible readings and their historical sources.
    SELECT d.* FROM matching_descriptors d
    SEMI JOIN (
        SELECT descriptor_id FROM observed_streams WHERE visible
        UNION ALL
        SELECT descriptor_id FROM missing_request_streams
        UNION ALL
        SELECT descriptor_id FROM filesystem_streams JOIN filesystem_mounts USING (mountpoint) WHERE NOT visible
    ) s ON s.descriptor_id = d.id
), selected_resources AS (
    SELECT DISTINCT resource_id FROM observed_descriptors
),
