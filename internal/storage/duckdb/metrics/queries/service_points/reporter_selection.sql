reporter_activity AS (
    SELECT unnest($10::STRUCT(service_instance_id VARCHAR, service_namespace VARCHAR, last_bucket BIGINT)[], recursive := true)
), selected_descriptors AS (
    SELECT d.*, r.service_instance_id, r.service_namespace, a.last_bucket,
           CASE WHEN r.anonymous_resource IS NOT NULL AND d.series_group <> 'service'
                THEN coalesce(r.anonymous_resource->'$.resource.attributes', '[]'::JSON) END AS attributes,
           r.anonymous_resource->>'$.schemaUrl' AS schema_url
    FROM observed_descriptors d JOIN service_resources r USING (resource_id)
    LEFT JOIN reporter_activity a ON d.series_group = 'service' AND r.service_instance_id = a.service_instance_id
        AND r.service_namespace = a.service_namespace
    -- An identified worker contributes to coverage through its last report.
    WHERE d.series_group <> 'service' OR r.service_instance_id = '' OR a.last_bucket IS NOT NULL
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
    SELECT d.*, struct_pack(id := d.service_instance_id, service_namespace := d.service_namespace,
                            resource := k.resource_key, schema_url := d.schema_url) AS reporter
    FROM selected_descriptors d LEFT JOIN attribute_documents a USING (attributes) LEFT JOIN resource_keys k USING (document_id)
), system_instances AS (
    SELECT reporter, row_number() OVER (ORDER BY reporter) AS instance_key
    FROM (SELECT DISTINCT reporter FROM descriptors WHERE series_group IN ('runtime', 'host'))
), selected_filesystem_streams AS (
    SELECT s.stream_identity, m.mount_key, s.measurement,
           dense_rank() OVER (PARTITION BY m.mount_key ORDER BY d.reporter, s.device) AS source_key
    FROM filesystem_streams s JOIN filesystem_mounts m USING (mountpoint) JOIN descriptors d ON d.id = s.descriptor_id
), pool_attributes AS (
    SELECT a.stream_identity, d.reporter, d.instrument_measurement AS pool_measurement,
           CASE WHEN d.series_group = 'sql_pool' THEN 'status' ELSE 'state' END AS state_key,
           json_transform(m.content, '{"attributes":[{"key":"VARCHAR","value":"JSON"}]}').attributes AS attributes
    FROM observed_streams a
    JOIN descriptors d ON d.id = a.descriptor_id AND d.series_group IN ('sql_pool', 'redis_pool')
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
    SELECT a.stream_identity, d.metric_name, d.metric_kind, d.aggregation_temporality, d.last_bucket,
           d.uses_lookback AND p.pool_key IS DISTINCT FROM 0 AS uses_lookback,
           d.series_group, coalesce(i.instance_key, p.pool_key, 0) AS instance_key, f.mount_key, f.source_key,
           coalesce(f.measurement, h.measurement, p.measurement) AS measurement
    FROM (
        SELECT stream_identity, descriptor_id FROM observed_streams
        UNION ALL
        SELECT stream_identity, descriptor_id FROM missing_request_streams
    ) a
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
),
