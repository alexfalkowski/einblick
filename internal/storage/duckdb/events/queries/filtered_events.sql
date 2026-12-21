WITH filtered_events AS (
    SELECT event_timestamp_ns, received_timestamp_ns, environment_source,
           source, id, event_type, service_name, environment_id, artifact_id, subject, spec_version,
           cdevents_version, data_schema, data_content_type, uses_received_time
    FROM events
    WHERE event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
      AND (? = '' OR service_name = ?)
      AND (? = '' OR environment_id = ?)
      AND (? = '' OR source = ?)
      AND (? = '' OR event_type = ?)
      AND (? = '' OR subject = ?)
      AND (? = '' OR id = ?)
)
