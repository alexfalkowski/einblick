SELECT id, event_timestamp_ns::VARCHAR, received_timestamp_ns::VARCHAR, resource, scope, record
FROM filtered_logs
WHERE event_timestamp_ns < ?::HUGEINT OR (event_timestamp_ns = ?::HUGEINT AND id < ?)
ORDER BY event_timestamp_ns DESC, id DESC
LIMIT ?;
