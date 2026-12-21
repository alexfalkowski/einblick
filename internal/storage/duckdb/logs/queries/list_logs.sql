SELECT selected_logs.id, selected_logs.event_timestamp_ns::VARCHAR, l.received_timestamp_ns::VARCHAR,
       r.content::VARCHAR AS resource, s.content::VARCHAR AS scope, l.timestamp_ns::VARCHAR,
       l.observed_timestamp_ns::VARCHAR, l.severity_number, l.trace_id, l.span_id, l.message, l.content
FROM (
    SELECT id, event_timestamp_ns
    FROM filtered_logs
    WHERE event_timestamp_ns < ?::HUGEINT OR (event_timestamp_ns = ?::HUGEINT AND id < ?)
    ORDER BY event_timestamp_ns DESC, id DESC
    LIMIT ?
) AS selected_logs
JOIN logs l ON l.id = selected_logs.id AND l.event_timestamp_ns = selected_logs.event_timestamp_ns
JOIN log_scopes s ON s.id = l.scope_id
JOIN log_resources r ON r.id = s.resource_id
ORDER BY selected_logs.event_timestamp_ns DESC, selected_logs.id DESC;
