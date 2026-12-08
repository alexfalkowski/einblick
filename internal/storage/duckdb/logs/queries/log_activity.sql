SELECT (((event_timestamp_ns - ?::UBIGINT) + ?::UBIGINT) // ?::UBIGINT)::INTEGER AS bucket_index,
       count(*) AS records
FROM filtered_logs
GROUP BY bucket_index;
