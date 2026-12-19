SELECT event_timestamp_ns::VARCHAR, event_type, environment_id, artifact_id
FROM events
WHERE service_name = ? AND event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
ORDER BY event_timestamp_ns, source, id;
