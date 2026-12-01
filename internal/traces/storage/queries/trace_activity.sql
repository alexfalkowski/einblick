SELECT (((start_timestamp_ns - ?::UBIGINT) + ?::UBIGINT) // ?::UBIGINT)::INTEGER AS bucket_index,
       count(*) AS traces
FROM matches
GROUP BY bucket_index;
