SELECT page.id, page.event_timestamp_ns::VARCHAR, l.received_timestamp_ns::VARCHAR,
       r.content::VARCHAR AS resource, s.content::VARCHAR AS scope, l.content::VARCHAR AS record
FROM (
    SELECT id, event_timestamp_ns
    FROM filtered_logs
    WHERE event_timestamp_ns < ?::HUGEINT OR (event_timestamp_ns = ?::HUGEINT AND id < ?)
    ORDER BY event_timestamp_ns DESC, id DESC
    LIMIT ?
) AS page
JOIN logs l ON l.id = page.id AND l.event_timestamp_ns = page.event_timestamp_ns
JOIN log_scopes s ON s.id = l.scope_id
JOIN log_resources r ON r.id = s.resource_id
ORDER BY page.event_timestamp_ns DESC, page.id DESC;
