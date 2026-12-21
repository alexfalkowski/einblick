SELECT (((event_timestamp_ns - ?::UBIGINT) + ?::UBIGINT) // ?::UBIGINT)::INTEGER AS bucket_index,
       count(*) AS events
FROM filtered_events
GROUP BY bucket_index;
