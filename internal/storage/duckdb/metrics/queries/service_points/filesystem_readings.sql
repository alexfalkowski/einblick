filesystem_points AS NOT MATERIALIZED (
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, s.mount_key, s.measurement, s.source_key
    FROM in_range a JOIN selected_filesystem_streams s USING (stream_identity)
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1, s.mount_key, s.measurement, s.source_key
    FROM metric_points m JOIN filesystem_predecessors p USING (stream_identity, event_timestamp_ns)
    JOIN selected_filesystem_streams s USING (stream_identity)
), filesystem_bucket_points AS (
    -- All measurements in a bucket come from the same reporting instance and device.
    SELECT * FROM filesystem_points
    QUALIFY source_key = first_value(source_key) OVER (
        PARTITION BY mount_key, bucket ORDER BY event_timestamp_ns DESC, source_key)
), filesystem_latest_samples AS (
    -- Capacity is a separate instrument. Used and available must come from the same usage sample.
    SELECT *, max(event_timestamp_ns) OVER (PARTITION BY mount_key, bucket, measurement = 'capacity') AS latest_ns
    FROM filesystem_bucket_points
), filesystem_readings AS (
    SELECT *,
           min(event_timestamp_ns) FILTER (WHERE measurement = 'capacity') OVER (PARTITION BY mount_key, bucket) AS first_capacity_ns,
           max(event_timestamp_ns) FILTER (WHERE measurement = 'free' AND event_timestamp_ns < latest_ns)
        OVER (PARTITION BY mount_key, bucket) AS prior_free_ns
    FROM filesystem_latest_samples
    QUALIFY event_timestamp_ns = latest_ns OR (measurement = 'free' AND event_timestamp_ns = prior_free_ns)
), filesystem_free_samples AS (
    SELECT mount_key, source_key, stream_identity, event_timestamp_ns,
           min(first_capacity_ns) AS first_capacity_ns, bool_or(bucket >= 0 AND event_timestamp_ns < latest_ns) AS prior_sample
    FROM filesystem_readings WHERE measurement = 'free'
    GROUP BY mount_key, source_key, stream_identity, event_timestamp_ns
), filesystem_skewed_samples AS (
    SELECT f.mount_key, f.source_key, f.stream_identity, f.event_timestamp_ns
    FROM filesystem_free_samples f
    ANTI JOIN filesystem_points c ON c.mount_key = f.mount_key AND c.source_key = f.source_key
        AND c.measurement = 'capacity' AND c.event_timestamp_ns = f.event_timestamp_ns
), filesystem_skewed_intervals AS (
    SELECT mount_key, source_key, min(event_timestamp_ns) AS first_ns, max(event_timestamp_ns) AS last_ns
    FROM filesystem_skewed_samples GROUP BY mount_key, source_key
), filesystem_observation_times AS (
    -- Keep the adjacent collection on either side, including its independently timed counterpart.
    SELECT mount_key, source_key, event_timestamp_ns, bool_or(measurement = 'free') AS has_free,
           bool_or(measurement = 'capacity') AS has_capacity
    FROM (
        SELECT mount_key, source_key, measurement,
               CASE WHEN m.event_timestamp_ns < i.first_ns THEN -1 WHEN m.event_timestamp_ns > i.last_ns THEN 1 ELSE 0 END AS side,
               CASE WHEN m.event_timestamp_ns BETWEEN i.first_ns AND i.last_ns THEN m.event_timestamp_ns END AS in_range_ns,
               unnest(CASE side WHEN -1 THEN max(DISTINCT m.event_timestamp_ns, 2) WHEN 1 THEN min(DISTINCT m.event_timestamp_ns, 2)
                           ELSE [in_range_ns] END) AS event_timestamp_ns
        FROM filesystem_skewed_intervals i JOIN selected_filesystem_streams s USING (mount_key, source_key)
        JOIN metric_points m ON m.stream_identity = s.stream_identity AND m.event_timestamp_ns >= $1::UBIGINT
        WHERE measurement IN ('free', 'capacity')
        GROUP BY mount_key, source_key, measurement, side, in_range_ns
    )
    GROUP BY mount_key, source_key, event_timestamp_ns
), filesystem_neighbors AS (
    SELECT *, max(event_timestamp_ns) FILTER (WHERE has_free) OVER earlier AS prior_free_ns,
           min(event_timestamp_ns) FILTER (WHERE has_free) OVER later AS next_free_ns,
           max(event_timestamp_ns) FILTER (WHERE has_capacity) OVER earlier AS prior_capacity_ns,
           min(event_timestamp_ns) FILTER (WHERE has_capacity) OVER later AS next_capacity_ns
    FROM filesystem_observation_times
    WINDOW earlier AS (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns ROWS BETWEEN UNBOUNDED PRECEDING AND 1 PRECEDING),
           later AS (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns ROWS BETWEEN 1 FOLLOWING AND UNBOUNDED FOLLOWING)
), filesystem_nearest AS (
    SELECT *, CASE WHEN has_free AND has_capacity THEN event_timestamp_ns
                   WHEN earlier_ns IS NULL THEN later_ns WHEN later_ns IS NULL THEN earlier_ns
                   WHEN event_timestamp_ns - earlier_ns <= later_ns - event_timestamp_ns THEN earlier_ns ELSE later_ns END AS partner_ns,
           CASE WHEN NOT (has_free AND has_capacity) AND event_timestamp_ns - earlier_ns = later_ns - event_timestamp_ns
                THEN later_ns END AS tied_ns
    FROM (
        SELECT *, CASE WHEN has_free THEN prior_capacity_ns ELSE prior_free_ns END AS earlier_ns,
               CASE WHEN has_free THEN next_capacity_ns ELSE next_free_ns END AS later_ns,
               CASE WHEN has_free THEN least(event_timestamp_ns - prior_free_ns, next_free_ns - event_timestamp_ns)
                    ELSE least(event_timestamp_ns - prior_capacity_ns, next_capacity_ns - event_timestamp_ns) END AS collection_interval_ns
        FROM filesystem_neighbors
    )
), filesystem_pairs AS (
    -- The instruments must choose one another within their local collection midpoints. This keeps a missing
    -- counterpart from pairing with a neighboring collection when the two streams have slightly different gaps.
    -- Two equally close limits can bracket a usage reading only when both choose it over every other reading.
    SELECT f.mount_key, f.source_key, f.event_timestamp_ns, min(c.event_timestamp_ns) AS earliest_ns, max(c.event_timestamp_ns) AS latest_ns
    FROM filesystem_nearest f JOIN filesystem_nearest c ON c.mount_key = f.mount_key AND c.source_key = f.source_key
        AND c.partner_ns = f.event_timestamp_ns AND c.tied_ns IS NULL AND c.event_timestamp_ns IN (f.partner_ns, f.tied_ns)
    WHERE f.has_free AND c.has_capacity AND (c.event_timestamp_ns = f.event_timestamp_ns OR f.tied_ns IS NOT NULL OR (
        f.collection_interval_ns IS NOT NULL AND c.collection_interval_ns IS NOT NULL AND
        2 * abs(f.event_timestamp_ns::HUGEINT - c.event_timestamp_ns) < least(f.collection_interval_ns, c.collection_interval_ns)))
    GROUP BY f.mount_key, f.source_key, f.event_timestamp_ns, f.tied_ns
    HAVING f.tied_ns IS NULL OR count(*) = 2
), filesystem_free_times AS (
    -- A newly arrived free reading may still be waiting for its limit. Keep its level visible.
    SELECT f.*, CASE WHEN k.event_timestamp_ns IS NULL THEN f.event_timestamp_ns ELSE p.earliest_ns END AS earliest_ns,
           CASE WHEN k.event_timestamp_ns IS NULL THEN f.event_timestamp_ns ELSE p.latest_ns END AS latest_ns
    FROM filesystem_free_samples f LEFT JOIN filesystem_skewed_samples k USING (stream_identity, event_timestamp_ns)
    LEFT JOIN filesystem_pairs p ON p.mount_key = k.mount_key AND p.source_key = k.source_key AND p.event_timestamp_ns = k.event_timestamp_ns
), filesystem_usage_intervals AS (
    SELECT mount_key, source_key, min(least(earliest_ns, first_capacity_ns)) AS first_ns, max(latest_ns) AS last_ns
    FROM filesystem_free_times WHERE earliest_ns IS NOT NULL AND latest_ns IS NOT NULL
    GROUP BY mount_key, source_key
), filesystem_capacity_predecessors AS (
    -- Only the last capacity before the earliest selected capacity is needed to establish its period.
    SELECT s.mount_key, s.source_key, max(m.event_timestamp_ns) AS capacity_ns
    FROM selected_filesystem_streams s JOIN filesystem_usage_intervals u USING (mount_key, source_key)
    JOIN metric_points m ON m.stream_identity = s.stream_identity AND m.event_timestamp_ns < u.first_ns
    WHERE s.measurement = 'capacity' AND m.event_timestamp_ns >= $1::UBIGINT
    GROUP BY s.mount_key, s.source_key
), filesystem_capacity_samples AS (
    -- A duplicate, stale or unusable capacity interrupts the preceding capacity period.
    SELECT mount_key, source_key, event_timestamp_ns,
           CASE WHEN count(*) = 1 THEN any_value(bytes) FILTER (
               WHERE bytes >= 0 AND isfinite(bytes) AND (coalesce(point.flags, 0) & 1) = 0) END AS capacity
    FROM (
        SELECT s.mount_key, s.source_key, m.event_timestamp_ns,
               json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point,
               coalesce(point['asInt']::DOUBLE, point['asDouble']) AS bytes
        FROM selected_filesystem_streams s JOIN filesystem_usage_intervals u USING (mount_key, source_key)
        LEFT JOIN filesystem_capacity_predecessors p USING (mount_key, source_key)
        JOIN metric_points m ON m.stream_identity = s.stream_identity
            AND m.event_timestamp_ns BETWEEN coalesce(p.capacity_ns, u.first_ns) AND u.last_ns
        WHERE s.measurement = 'capacity'
    )
    GROUP BY mount_key, source_key, event_timestamp_ns
), filesystem_capacity_changes AS (
    SELECT * FROM filesystem_capacity_samples
    QUALIFY capacity IS DISTINCT FROM lag(capacity) OVER (PARTITION BY mount_key, source_key ORDER BY event_timestamp_ns)
), filesystem_free_capacity AS (
    -- Two free-space readings are comparable only during the same known capacity period.
    SELECT f.stream_identity, f.event_timestamp_ns, c.event_timestamp_ns AS capacity_since_ns
    FROM filesystem_free_times f ASOF JOIN filesystem_capacity_changes c
        ON c.mount_key = f.mount_key AND c.source_key = f.source_key AND f.latest_ns >= c.event_timestamp_ns
    WHERE c.capacity IS NOT NULL AND c.event_timestamp_ns <= f.earliest_ns
      -- A resize early in the bucket also invalidates a later two-sample rate.
      AND NOT (f.prior_sample AND c.event_timestamp_ns > coalesce(f.first_capacity_ns, c.event_timestamp_ns))
),
