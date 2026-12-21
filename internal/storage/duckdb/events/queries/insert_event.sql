INSERT INTO events (
    source, id, event_type, subject, spec_version, data_schema, data_content_type,
    uses_received_time, event_timestamp_ns, received_timestamp_ns, cdevents_version,
    service_name, environment_id, environment_source, artifact_id, extensions, content
)
VALUES (?, ?, ?, nullif(?, ''), ?, nullif(?, ''), nullif(?, ''),
        ?, ?::UBIGINT, ?::UBIGINT, nullif(?, ''),
        nullif(?, ''), nullif(?, ''), ?, nullif(?, ''), ?::JSON, nullif(?, '')::JSON)
ON CONFLICT (source, id) DO NOTHING;
