wait_streams AS (
    SELECT stream_identity, dense_rank() OVER (ORDER BY series_group, instance_key) AS pool_key, measurement = 'waits' AS is_count
    FROM streams WHERE instance_key > 0 AND measurement IN ('waits', 'wait_ms', 'wait_ns')
), wait_points AS MATERIALIZED (
    SELECT w.pool_key, w.is_count, p.event_timestamp_ns, p.bucket
    FROM (
        SELECT stream_identity, event_timestamp_ns, bucket FROM in_range
        UNION ALL
        SELECT m.stream_identity, m.event_timestamp_ns, -1
        FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
    ) p JOIN wait_streams w USING (stream_identity)
), wait_times AS (
    SELECT pool_key, event_timestamp_ns, count(*) FILTER (WHERE is_count) AS counts,
           count(*) FILTER (WHERE NOT is_count) AS durations
    FROM wait_points GROUP BY pool_key, event_timestamp_ns
), wait_neighbors AS (
    -- Exact endpoints pair directly. For independently timestamped instruments, examine the neighboring
    -- observations of the other instrument across exports. A lone observation cannot establish a cadence.
    SELECT t.*, max(event_timestamp_ns) FILTER (WHERE counts > 0) OVER earlier AS earlier_count,
           min(event_timestamp_ns) FILTER (WHERE counts > 0) OVER later AS later_count,
           max(event_timestamp_ns) FILTER (WHERE durations > 0) OVER earlier AS earlier_duration,
           min(event_timestamp_ns) FILTER (WHERE durations > 0) OVER later AS later_duration
    FROM wait_times t SEMI JOIN (
        SELECT pool_key FROM wait_times GROUP BY pool_key
        HAVING count(*) FILTER (WHERE counts > 0) > 1 AND count(*) FILTER (WHERE durations > 0) > 1
           AND bool_or(counts = 0 OR durations = 0)
    ) s USING (pool_key)
    WINDOW earlier AS (PARTITION BY pool_key ORDER BY event_timestamp_ns ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
           later AS (PARTITION BY pool_key ORDER BY event_timestamp_ns ROWS BETWEEN 1 FOLLOWING AND UNBOUNDED FOLLOWING)
), wait_partners AS (
    SELECT pool_key, event_timestamp_ns, is_count, earlier_peer_ns, later_peer_ns,
           CASE WHEN earlier_ns IS NULL THEN later_ns WHEN later_ns IS NULL THEN earlier_ns
                WHEN event_timestamp_ns - earlier_ns < later_ns - event_timestamp_ns THEN earlier_ns
                WHEN event_timestamp_ns - earlier_ns > later_ns - event_timestamp_ns THEN later_ns END AS partner_ns
    FROM (
        SELECT pool_key, event_timestamp_ns, counts = 1 AS is_count,
               CASE WHEN counts = 1 THEN earlier_count ELSE earlier_duration END AS earlier_peer_ns,
               CASE WHEN counts = 1 THEN later_count ELSE later_duration END AS later_peer_ns,
               CASE WHEN counts = 1 THEN earlier_duration ELSE earlier_count END AS earlier_ns,
               CASE WHEN counts = 1 THEN later_duration ELSE later_count END AS later_ns
        FROM wait_neighbors WHERE (counts = 1 AND durations = 0) OR (counts = 0 AND durations = 1)
    )
), wait_candidates AS (
    -- Both endpoints must choose each other uniquely. Tied, duplicated, and unpaired readings stay separate.
    SELECT c.pool_key, c.event_timestamp_ns AS collection_ns, d.event_timestamp_ns AS duration_ns,
           c.earlier_peer_ns AS earlier_count, d.earlier_peer_ns AS earlier_duration,
           c.later_peer_ns AS later_count, d.later_peer_ns AS later_duration
    FROM wait_partners c JOIN wait_partners d ON d.pool_key = c.pool_key AND d.event_timestamp_ns = c.partner_ns
        AND d.partner_ns = c.event_timestamp_ns
    WHERE c.is_count AND NOT d.is_count
), skewed_collections AS (
    -- A lone count and duration can belong to different incomplete snapshots. Confirm the pairing
    -- with a neighboring pair that is consecutive in both instruments, independent of export packaging.
    SELECT pool_key, collection_ns, duration_ns FROM wait_candidates
    WINDOW by_pool AS (PARTITION BY pool_key ORDER BY collection_ns)
    QUALIFY (lag(collection_ns) OVER by_pool = earlier_count AND lag(duration_ns) OVER by_pool = earlier_duration)
         OR (lead(collection_ns) OVER by_pool = later_count AND lead(duration_ns) OVER by_pool = later_duration)
), unmatched_collections AS (
    SELECT p.pool_key FROM wait_points p LEFT JOIN skewed_collections c
        ON c.pool_key = p.pool_key AND NOT p.is_count AND c.duration_ns = p.event_timestamp_ns
    GROUP BY p.pool_key, p.bucket, coalesce(c.collection_ns, p.event_timestamp_ns)
    HAVING count(*) <> 2 OR count(*) FILTER (WHERE is_count) <> 1
), paired_pools AS (
    -- Compress a pair only if both full series are stable and every collection has both operands.
    SELECT w.pool_key FROM wait_streams w
    LEFT JOIN (SELECT DISTINCT stream_identity FROM stable_counter_buckets) b USING (stream_identity)
    ANTI JOIN unmatched_collections u ON u.pool_key = w.pool_key
    GROUP BY w.pool_key HAVING count(*) = 2 AND count(b.stream_identity) = 2 AND count(*) FILTER (WHERE w.is_count) = 1
), compact_counter_buckets AS (
    SELECT b.* FROM stable_counter_buckets b LEFT JOIN wait_streams w USING (stream_identity)
    LEFT JOIN paired_pools p USING (pool_key)
    WHERE w.pool_key IS NULL OR p.pool_key IS NOT NULL
), pool_wait_collections AS (
    SELECT w.stream_identity, c.duration_ns AS event_timestamp_ns, c.collection_ns
    FROM skewed_collections c JOIN wait_streams w USING (pool_key) WHERE NOT w.is_count
),
