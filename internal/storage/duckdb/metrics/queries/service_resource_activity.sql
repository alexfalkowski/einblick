-- Any metric can establish that a worker is still reporting, even if it has no chart.
WITH selected_resources AS (
    SELECT s.resource_id, max(m.event_timestamp_ns) AS last_ns
    FROM metric_points m
    JOIN metric_descriptors d ON d.id = m.descriptor_id
    JOIN metric_scopes s ON s.id = d.scope_id
    JOIN metric_resources r ON r.id = s.resource_id
    WHERE r.service_name = $5::VARCHAR AND r.service_instance_id <> ''
      AND m.event_timestamp_ns BETWEEN $1::UBIGINT AND $2::UBIGINT
    GROUP BY s.resource_id
),
