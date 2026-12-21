SELECT coalesce(content::VARCHAR, ''), extensions::VARCHAR,
       event_type, coalesce(subject, ''), spec_version, coalesce(data_schema, ''),
       coalesce(data_content_type, ''), uses_received_time, event_timestamp_ns
FROM events
WHERE source = ? AND id = ?;
