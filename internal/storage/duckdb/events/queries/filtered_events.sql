WITH filtered_events AS (
    SELECT event_timestamp_ns, received_timestamp_ns, environment_source,
           source, id, event_type, service_name, environment_id, artifact_id
    FROM events
    WHERE event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
      AND (? = '' OR service_name = ?)
      AND (? = '' OR environment_id = ?)
)
