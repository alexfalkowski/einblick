observations AS (
    SELECT arg_min(point_id, start_timestamp_ns) AS point_id, stream_identity, min(start_timestamp_ns) AS start_timestamp_ns,
           event_timestamp_ns, any_value(bucket) AS bucket, bool_or(prior_sample) AS prior_sample, count(*) > 1 AS ambiguous
    FROM selected_points p
    ANTI JOIN compact_counter_buckets b ON p.stream_identity = b.stream_identity AND p.bucket = b.bucket
        AND p.event_timestamp_ns <> b.last_ns AND p.event_timestamp_ns <> b.first_sample_ns
    GROUP BY stream_identity, event_timestamp_ns
), observed_values AS (
    SELECT o.*, s.metric_name, s.metric_kind, s.aggregation_temporality, s.instance_key, s.series_group, s.last_bucket,
           s.mount_key, s.source_key, CASE WHEN o.prior_sample THEN 'prior_' || s.measurement ELSE s.measurement END AS measurement,
           m.flags, m.int_value, m.double_value, m.sample_count,
           json_transform(m.distribution, '{"bounds":["DOUBLE"],"counts":["UBIGINT"]}') AS distribution
    FROM observations o
    JOIN streams s USING (stream_identity)
    JOIN metric_points m ON m.id = o.point_id
), readings AS (
    SELECT * EXCLUDE (flags, int_value, double_value, sample_count, distribution),
           struct_pack(flags := flags, asInt := int_value, asDouble := double_value,
                       count := sample_count, explicitBounds := distribution.bounds,
                       bucketCounts := distribution.counts) AS point
    FROM observed_values
), histogram_streams AS (
    -- A reset anywhere in the selected readings rules out endpoint subtraction for the stream.
    SELECT stream_identity, min(event_timestamp_ns) AS first_event_ns, arg_min(point_id, event_timestamp_ns) AS first_point_id,
           any_value(last_bucket) AS last_bucket, min(start_timestamp_ns) = max(start_timestamp_ns) AS fixed_start
    FROM readings WHERE metric_kind = 'histogram'
    GROUP BY stream_identity
), histogram_attributes AS (
    -- Classify outcomes from the first observation, including a retained predecessor.
    SELECT h.stream_identity, h.first_event_ns, h.last_bucket,
           json_transform(m.attributes, '{"values":[{"key":"VARCHAR","value":{
               "intValue":"BIGINT","stringValue":"VARCHAR","boolValue":"BOOLEAN"}}]}').values AS attributes
    FROM histogram_streams h JOIN metric_points m ON m.id = h.first_point_id
), cumulative_readings AS (
    SELECT stream_identity, bucket, start_timestamp_ns, event_timestamp_ns, ambiguous, point,
           coalesce(point.count, 0) AS sample_count,
           lag(coalesce(point.count, 0)) OVER stream_readings AS previous_count,
           lag(coalesce(point.explicitBounds, []::DOUBLE[])) OVER stream_readings AS previous_bounds,
           lag(point.bucketCounts) OVER stream_readings AS previous_counts
    FROM readings JOIN histogram_streams h USING (stream_identity)
    WHERE h.fixed_start AND metric_kind = 'histogram' AND aggregation_temporality = $9::INTEGER
    WINDOW stream_readings AS (PARTITION BY stream_identity ORDER BY event_timestamp_ns)
), histogram_endpoints AS (
    -- Differences telescope over a single cumulative sequence with nondecreasing counts and fixed bounds.
    SELECT stream_identity, bucket, min(start_timestamp_ns) AS start_ns,
           arg_min(struct_pack(end_ns := event_timestamp_ns, count := sample_count, counts := point.bucketCounts),
                   event_timestamp_ns) AS first_reading,
           arg_max(struct_pack(end_ns := event_timestamp_ns, count := sample_count, counts := point.bucketCounts),
                   event_timestamp_ns) AS last_reading,
           any_value(point.explicitBounds) AS bounds,
           bool_and(coalesce(NOT ambiguous AND (coalesce(point.flags, 0) & 1) = 0 AND start_timestamp_ns > 0
                    AND start_timestamp_ns < event_timestamp_ns AND len(point.bucketCounts) > 0
                    AND (previous_count IS NULL OR
                        (sample_count >= previous_count
                         AND coalesce(point.explicitBounds, []::DOUBLE[]) = previous_bounds
                         AND len(point.bucketCounts) = len(previous_counts)
                         AND list_bool_and(list_transform(point.bucketCounts, lambda count, i: count >= previous_counts[i])))), false)) AS can_aggregate
    FROM cumulative_readings
    GROUP BY stream_identity, bucket
), histogram_baselines AS (
    SELECT *, lag(last_reading) OVER stream_buckets AS previous_reading
    FROM histogram_endpoints
    WINDOW stream_buckets AS (PARTITION BY stream_identity ORDER BY bucket)
    QUALIFY bool_and(can_aggregate) OVER (PARTITION BY stream_identity)
), histogram_buckets AS (
    -- Before the retention boundary, a collection without a retained predecessor has unknown coverage.
    SELECT b.*,
           -- Only the first visible summary carries the outcome from the first observation.
           CASE WHEN previous_reading IS NULL THEN first_reading.end_ns
                WHEN previous_reading.end_ns < $2::UBIGINT THEN previous_reading.end_ns END AS outcome_timestamp_ns,
           previous_reading IS NULL AND start_ns < $1::UBIGINT AS missing_baseline,
           coalesce(previous_reading, CASE WHEN start_ns < $1::UBIGINT THEN first_reading END) AS baseline
    FROM histogram_baselines b
    WHERE bucket >= 0
), histogram_states AS (
    -- An unchanged cumulative histogram adds elapsed time without adding calls or distribution counts.
    -- Keep both endpoints so Go still sees the full interval and the boundaries of resets and gaps.
    -- Bit 0 is the OTLP no-recorded-value flag.
    SELECT readings.*,
           CASE WHEN metric_kind = 'histogram' AND aggregation_temporality = $9::INTEGER
                  AND bucket >= 0 AND NOT ambiguous AND coalesce(point.flags & 1, 0) = 0
                  AND start_timestamp_ns > 0 AND start_timestamp_ns < event_timestamp_ns
                THEN struct_pack(start_ns := start_timestamp_ns, count := coalesce(point.count, 0),
                                 bounds := point.explicitBounds, counts := point.bucketCounts)
           END AS cumulative_histogram
    FROM readings
    ANTI JOIN histogram_buckets USING (stream_identity)
), service_readings AS (
    SELECT stream_identity, start_timestamp_ns, event_timestamp_ns, aggregation_temporality,
           bucket, ambiguous, metric_name, metric_kind, series_group, instance_key, mount_key, source_key, measurement,
           point, NULL::DOUBLE AS elapsed_seconds, false AS missing_baseline, event_timestamp_ns AS outcome_timestamp_ns
    FROM histogram_states
    WINDOW bucket_readings AS (PARTITION BY stream_identity, bucket ORDER BY event_timestamp_ns)
    QUALIFY cumulative_histogram IS NULL
        OR cumulative_histogram IS DISTINCT FROM lag(cumulative_histogram) OVER bucket_readings
        OR cumulative_histogram IS DISTINCT FROM lead(cumulative_histogram) OVER bucket_readings
    UNION ALL
    SELECT b.stream_identity, b.start_ns, b.last_reading.end_ns, s.aggregation_temporality,
           b.bucket, false, s.metric_name, s.metric_kind, s.series_group, s.instance_key, NULL, NULL, NULL,
           struct_pack(flags := 0::UINTEGER, asInt := NULL::BIGINT, asDouble := NULL::DOUBLE,
                       count := b.last_reading.count - coalesce(b.baseline.count, 0), explicitBounds := b.bounds,
                       bucketCounts := list_transform(b.last_reading.counts,
                                                     lambda count, i: count - coalesce(b.baseline.counts[i], 0))),
           (b.last_reading.end_ns - coalesce(b.baseline.end_ns, b.start_ns))::DOUBLE / 1000000000,
           b.missing_baseline, b.outcome_timestamp_ns
    FROM histogram_buckets b JOIN streams s USING (stream_identity)
)
