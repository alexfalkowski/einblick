INSERT INTO events (
    source, id, event_type, event_timestamp_ns, received_timestamp_ns, service_name,
    environment_id, environment_source, artifact_id, content
)
VALUES (?, ?, ?, ?::UBIGINT, ?::UBIGINT, ?, ?, ?, ?, ?::JSON)
ON CONFLICT (source, id) DO NOTHING;
