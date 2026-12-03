WITH parameters AS (
    SELECT ?::UBIGINT AS retention_start, ?::VARCHAR AS service_name, ?::VARCHAR AS instance_id
), instruments AS (
    SELECT DISTINCT r.service_name, s.scope_name,
           s.scope_version AS scope_version,
           d.metric_name, d.metric_unit, d.metric_kind, d.aggregation_temporality, d.is_monotonic
    FROM metric_points m
    JOIN metric_descriptors d ON d.id = m.descriptor_id
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    CROSS JOIN parameters p
    WHERE m.event_timestamp_ns >= p.retention_start
      AND (p.service_name IS NULL OR r.service_name = p.service_name)
      AND (p.instance_id IS NULL OR r.service_instance_id = p.instance_id)
), keyed AS (
    SELECT sha256(to_json(i)::VARCHAR) AS metric_key, i.*
    FROM instruments i
)
SELECT * FROM keyed
WHERE metric_key > ?
ORDER BY metric_key
LIMIT ?;
