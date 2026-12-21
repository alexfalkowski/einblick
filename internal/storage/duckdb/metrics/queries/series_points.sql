WITH parameters AS (
    SELECT ?::UBIGINT AS retention_start, ?::UBIGINT AS start_time, ?::UBIGINT AS last_time,
           ?::HUGEINT AS bucket_offset, ?::HUGEINT AS bucket_width,
           ?::VARCHAR AS service_name, ?::VARCHAR AS instance_id, ?::VARCHAR AS scope_name, ?::VARCHAR AS scope_version,
           ?::VARCHAR AS metric_name, ?::VARCHAR AS metric_unit, ?::VARCHAR AS metric_kind,
           ?::INTEGER AS temporality, ?::BOOLEAN AS is_monotonic, ?::BOOLEAN AS lookback,
           ?::BOOLEAN AS combine_series, ?::VARCHAR AS after_key
), candidates AS (
    SELECT lower(hex(m.stream_identity)) AS series_key, m.start_timestamp_ns, m.event_timestamp_ns,
           d.aggregation_temporality, m.flags, m.int_value, m.double_value,
           m.sample_count, m.distribution, m.attributes,
           CASE WHEN p.combine_series THEN '' ELSE r.content::VARCHAR END AS resource,
           CASE WHEN p.combine_series THEN '' ELSE s.content::VARCHAR END AS scope,
           CASE WHEN m.event_timestamp_ns < p.start_time THEN -1 ELSE
               (m.event_timestamp_ns::HUGEINT - p.start_time::HUGEINT + p.bucket_offset) // p.bucket_width
           END AS bucket
    FROM metric_points m
    JOIN metric_descriptors d ON d.id = m.descriptor_id
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    CROSS JOIN parameters p
    WHERE m.event_timestamp_ns BETWEEN p.retention_start AND p.last_time
      AND (p.lookback OR m.event_timestamp_ns >= p.start_time)
      AND r.service_name = p.service_name
      AND (p.instance_id IS NULL OR r.service_instance_id = p.instance_id)
      AND s.scope_name = p.scope_name
      AND s.scope_version = p.scope_version
      AND d.metric_name = p.metric_name AND d.metric_unit = p.metric_unit AND d.metric_kind = p.metric_kind
      AND d.aggregation_temporality = p.temporality AND d.is_monotonic = p.is_monotonic
      AND (p.combine_series OR lower(hex(m.stream_identity)) > p.after_key)
), selected_series AS (
    SELECT DISTINCT series_key FROM candidates WHERE bucket >= 0
    ORDER BY series_key LIMIT ?
), matched_points AS (
    SELECT c.* FROM candidates c, parameters p
    WHERE (p.combine_series AND c.series_key IN (SELECT series_key FROM candidates WHERE bucket >= 0))
       OR (NOT p.combine_series AND c.series_key IN (SELECT series_key FROM selected_series))
), points AS (
    SELECT * FROM matched_points WHERE bucket >= 0
    UNION ALL
    SELECT * FROM matched_points WHERE bucket < 0
    QUALIFY dense_rank() OVER (PARTITION BY series_key ORDER BY event_timestamp_ns DESC) = 1
), ordered AS (
    SELECT *, row_number() OVER (PARTITION BY series_key ORDER BY event_timestamp_ns, start_timestamp_ns) AS series_row,
           count(*) OVER (PARTITION BY series_key, event_timestamp_ns) > 1 AS ambiguous
    FROM points
    QUALIFY row_number() OVER (PARTITION BY series_key, event_timestamp_ns ORDER BY start_timestamp_ns) = 1
)
SELECT series_key, start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
       flags, int_value, double_value, sample_count, distribution::VARCHAR,
       CASE WHEN series_row = 1 AND resource <> '' THEN attributes::VARCHAR ELSE '' END,
       bucket::BIGINT, ambiguous, CASE WHEN series_row = 1 THEN resource ELSE '' END,
       CASE WHEN series_row = 1 THEN scope ELSE '' END
FROM ordered
ORDER BY series_key, event_timestamp_ns, start_timestamp_ns;
