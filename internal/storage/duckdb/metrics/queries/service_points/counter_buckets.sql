selected_points AS (
    -- Interval calculations need their predecessors. Only level measurements select the latest point.
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, false AS prior_sample
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL AND s.uses_lookback
    UNION ALL
    SELECT a.point_id, a.stream_identity, a.start_timestamp_ns, a.event_timestamp_ns, a.bucket, false
    FROM in_range a JOIN streams s USING (stream_identity)
    WHERE s.mount_key IS NULL AND NOT s.uses_lookback
    -- Connection states share a gauge snapshot. A missing state in its latest collection must stay missing.
    QUALIFY a.event_timestamp_ns = max(a.event_timestamp_ns) OVER (
        PARTITION BY a.bucket, s.series_group, s.instance_key,
            CASE WHEN s.measurement IN ('open', 'idle', 'in_use') AND s.series_group IN ('sql_pool', 'redis_pool')
                 THEN NULL ELSE a.stream_identity END)
    UNION ALL
    SELECT point_id, stream_identity, start_timestamp_ns, event_timestamp_ns, bucket, bucket >= 0 AND event_timestamp_ns < latest_ns
    FROM filesystem_readings
    UNION ALL
    SELECT m.id, m.stream_identity, m.start_timestamp_ns, m.event_timestamp_ns, -1, false
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
), counter_streams AS MATERIALIZED (
    -- Partition the counter windows by a small key instead of carrying the stream digest through them.
    SELECT stream_identity, row_number() OVER () AS counter_key
    FROM streams s
    WHERE s.metric_kind = 'sum'
      AND s.uses_lookback AND s.aggregation_temporality = $10::INTEGER
), counter_values AS (
    -- Read counter payloads directly so the range of selected points need not be buffered for this pass.
    SELECT s.counter_key, m.start_timestamp_ns, m.event_timestamp_ns,
           ((m.event_timestamp_ns::HUGEINT - $2::HUGEINT + $4::HUGEINT) // $5::HUGEINT)::BIGINT AS bucket,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point
    FROM metric_points m JOIN counter_streams s USING (stream_identity)
    WHERE m.event_timestamp_ns BETWEEN $2::UBIGINT AND $3::UBIGINT
    UNION ALL
    SELECT s.counter_key, m.start_timestamp_ns, m.event_timestamp_ns, -1,
           json_transform(m.content, '{"flags":"UINTEGER","asInt":"BIGINT","asDouble":"DOUBLE"}') AS point
    FROM metric_points m JOIN predecessors USING (stream_identity, event_timestamp_ns)
    JOIN counter_streams s USING (stream_identity)
), ordered_counters AS (
    SELECT *, lag(struct_pack(asInt := point.asInt, asDouble := point.asDouble)) OVER stream_order AS previous
    FROM counter_values
    WINDOW stream_order AS (PARTITION BY counter_key ORDER BY event_timestamp_ns)
), counter_endpoints AS (
    SELECT counter_key, bucket,
           min(start_timestamp_ns) AS min_start_ns, max(start_timestamp_ns) AS max_start_ns,
           min(event_timestamp_ns) AS first_ns, max(event_timestamp_ns) AS last_ns,
           bool_and(coalesce((coalesce(point.flags, 0) & 1) = 0
                            AND start_timestamp_ns > 0 AND start_timestamp_ns < event_timestamp_ns
                            AND CASE WHEN point.asInt IS NOT NULL THEN
                                   point.asInt >= 0 AND (previous IS NULL OR point.asInt >= previous.asInt)
                                 ELSE isfinite(point.asDouble) AND point.asDouble >= 0
                                    AND (previous IS NULL OR point.asDouble >= previous.asDouble) END, false)) AS usable
    FROM ordered_counters GROUP BY counter_key, bucket
), stable_counter_buckets AS (
    -- Stable cumulative intervals telescope. Keep the first sample for missing-baseline
    -- handling and the last sample of each bucket. A fixed start also makes each collection
    -- timestamp unique under the point key.
    SELECT stream_identity, bucket, last_ns, min(first_ns) OVER by_stream AS first_sample_ns
    FROM counter_endpoints JOIN counter_streams USING (counter_key)
    WINDOW by_stream AS (PARTITION BY counter_key)
    QUALIFY min(min_start_ns) OVER by_stream = max(max_start_ns) OVER by_stream AND bool_and(usable) OVER by_stream
),
