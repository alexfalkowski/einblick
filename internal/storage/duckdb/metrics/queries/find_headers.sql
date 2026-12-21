WITH requested AS (
    SELECT generate_subscripts($1::VARCHAR[], 1) - 1 AS ordinal,
           unnest($1::VARCHAR[]) AS descriptor, unnest($2::BIGINT[]) AS scope_index
)
SELECT q.ordinal,
       coalesce(r.id, nextval('metric_row_id')), r.id IS NOT NULL,
       coalesce(s.id, nextval('metric_row_id')), s.id IS NOT NULL,
       coalesce(d.id, nextval('metric_row_id')), d.id IS NOT NULL
FROM requested q
LEFT JOIN metric_resources r ON r.content = ($5::VARCHAR[])[($4::BIGINT[])[q.scope_index]]
LEFT JOIN metric_scopes s ON s.resource_id = r.id AND s.content = ($3::VARCHAR[])[q.scope_index]
LEFT JOIN metric_descriptors d ON d.scope_id = s.id AND d.content = q.descriptor;
