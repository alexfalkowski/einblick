WITH parameters AS (
    SELECT ?::UBIGINT AS start_time, ?::UBIGINT AS last_time, ?::VARCHAR AS service_name, ?::JSON AS resource_attributes
)
SELECT r.service_instance_id
FROM metric_points m
JOIN metric_descriptors d ON d.id = m.descriptor_id
JOIN metric_scopes s ON s.id = d.scope_id
JOIN metric_resources r ON r.id = s.resource_id
CROSS JOIN parameters q
WHERE r.service_name = q.service_name AND r.service_instance_id <> ''
  AND m.event_timestamp_ns BETWEEN q.start_time AND q.last_time
  AND NOT EXISTS (
      SELECT 1 FROM json_each(q.resource_attributes) AS required
      WHERE NOT EXISTS (
          SELECT 1 FROM json_each(r.content, '$.resource.attributes') AS actual
          WHERE (actual.value->>'$.key') = required.key
            AND (actual.value->'$.value.stringValue') = required.value))
GROUP BY r.service_instance_id
ORDER BY max(m.event_timestamp_ns) DESC, r.service_instance_id;
