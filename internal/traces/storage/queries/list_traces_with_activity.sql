, activity AS (
    SELECT (((latest.start_timestamp_ns - $11::UBIGINT) + $12::UBIGINT) // $13::UBIGINT)::INTEGER AS bucket_index,
           count(*) AS bucket_count
    FROM matches
    GROUP BY bucket_index
)
SELECT *
FROM page_rows
UNION ALL
SELECT 0::BIGINT, '', '', '', '', '', 0::UBIGINT, 0::UBIGINT, bucket_index, bucket_count
FROM activity
-- Read all buckets before the page reader stops at the extra pagination row.
ORDER BY bucket_index NULLS LAST, start_timestamp_ns DESC, id DESC;
