SELECT event_timestamp_ns::VARCHAR, received_timestamp_ns::VARCHAR, environment_source,
       source, id, event_type, service_name, environment_id, artifact_id
FROM events
WHERE event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
  AND (? = '' OR service_name = ?)
  AND (? = '' OR environment_id = ?)
  AND (event_timestamp_ns, source, id) < (?::HUGEINT, ?::VARCHAR, ?::VARCHAR)
ORDER BY event_timestamp_ns DESC, source DESC, id DESC
LIMIT ?;
