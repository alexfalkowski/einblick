, activity AS (
    SELECT (((latest.start_timestamp_ns - $11::UBIGINT) + $12::UBIGINT) // $13::UBIGINT)::INTEGER AS bucket_index,
           count(*) AS bucket_count
    FROM matches
    GROUP BY bucket_index
)
SELECT *
FROM trace_summaries
UNION ALL
SELECT 0::BIGINT, '', '', '', '', '', 0::UBIGINT, 0::UBIGINT, bucket_index, bucket_count
FROM activity
-- Read all buckets before the extra summary used to detect a continuation.
ORDER BY bucket_index NULLS LAST, start_timestamp_ns DESC, id DESC;
