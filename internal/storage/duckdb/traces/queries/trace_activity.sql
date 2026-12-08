, latest_starts AS (
    SELECT max(start_timestamp_ns) AS start_timestamp_ns
    FROM matching_spans
    GROUP BY trace_id
)
SELECT (((start_timestamp_ns - $10::UBIGINT) + $11::UBIGINT) // $12::UBIGINT)::INTEGER AS bucket_index,
       count(*) AS traces
FROM latest_starts
GROUP BY bucket_index;
