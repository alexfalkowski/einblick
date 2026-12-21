SELECT event_timestamp_ns::VARCHAR, received_timestamp_ns::VARCHAR, environment_source,
       source, id, event_type, coalesce(service_name, ''), coalesce(environment_id, ''), coalesce(artifact_id, ''),
       coalesce(subject, ''), spec_version, coalesce(cdevents_version, ''), coalesce(data_schema, ''),
       coalesce(data_content_type, ''), uses_received_time
FROM filtered_events
WHERE (event_timestamp_ns, source, id) < (?::HUGEINT, ?::VARCHAR, ?::VARCHAR)
ORDER BY event_timestamp_ns DESC, source DESC, id DESC
LIMIT ?;
