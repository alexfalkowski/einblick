SELECT (((event_timestamp_ns - ?::UBIGINT) + ?::UBIGINT) // ?::UBIGINT)::INTEGER AS bucket_index,
       count(*) AS deployments
FROM filtered_events
GROUP BY bucket_index;
