-- A worker can keep reporting other metrics while a request series is missing.
SELECT r.service_instance_id,
       ((max(m.event_timestamp_ns)::HUGEINT - $1::HUGEINT + $3::HUGEINT) // $4::HUGEINT)::BIGINT AS last_bucket
FROM metric_points m
JOIN metric_descriptors d ON d.id = m.descriptor_id
JOIN metric_scopes s ON s.id = d.scope_id
JOIN metric_resources r ON r.id = s.resource_id
WHERE r.service_name = $5::VARCHAR AND r.service_instance_id <> ''
  AND m.event_timestamp_ns BETWEEN $1::UBIGINT AND $2::UBIGINT
  AND NOT EXISTS (
      SELECT 1 FROM json_each($6::JSON) AS required
      WHERE NOT EXISTS (
          SELECT 1 FROM json_each(r.content, '$.resource.attributes') AS actual
          WHERE (actual.value->>'$.key') = required.key
            AND (actual.value->'$.value.stringValue') = required.value))
GROUP BY r.service_instance_id
ORDER BY max(m.event_timestamp_ns) DESC, r.service_instance_id;
