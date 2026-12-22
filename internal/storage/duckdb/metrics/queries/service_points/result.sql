SELECT hex(r.stream_identity), start_timestamp_ns, r.event_timestamp_ns, aggregation_temporality,
       bucket, ambiguous, metric_name, metric_kind, instance_key,
       coalesce(point.flags, 0), point.asInt, CASE WHEN isfinite(point.asDouble) THEN point.asDouble END,
       coalesce(point.count, 0), point.explicitBounds, point.bucketCounts,
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'http.response.status_code')).value.intValue, 0),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'rpc.status_code')).value.stringValue,
                list_first(list_filter(attributes, lambda a: a.key = 'rpc.response.status_code')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'status')).value.stringValue, ''),
       coalesce(list_first(list_filter(attributes, lambda a: a.key = 'error.type')).value.stringValue, ''),
       coalesce(len(list_filter(attributes, lambda a: a.key = 'otel.metric.overflow' AND a.value.boolValue)) > 0, false),
       coalesce(r.mount_key, 0), coalesce(r.source_key, 0), coalesce(mountpoint, ''), coalesce(measurement, ''), r.series_group,
       elapsed_seconds, missing_baseline,
       -- The first histogram row carries the stream's start, even when a summary absorbed a retained predecessor.
       CASE WHEN h.first_event_ns >= $2::UBIGINT THEN r.bucket ELSE 0 END AS first_expected_bucket,
       -- Anonymous streams remain expected until the end of the window.
       coalesce(h.last_bucket, $11::BIGINT) AS last_expected_bucket,
       coalesce(c.capacity_since_ns, 0), coalesce(w.collection_ns, r.event_timestamp_ns)
FROM service_readings r
LEFT JOIN histogram_attributes h ON h.stream_identity = r.stream_identity
    AND r.outcome_timestamp_ns = h.first_event_ns
LEFT JOIN filesystem_mounts f ON f.mount_key = r.mount_key
LEFT JOIN filesystem_free_capacity c ON c.stream_identity = r.stream_identity AND c.event_timestamp_ns = r.event_timestamp_ns
LEFT JOIN pool_wait_collections w ON w.stream_identity = r.stream_identity AND w.event_timestamp_ns = r.event_timestamp_ns
-- Apply unattributable pool observations (key zero) after aggregating the named pools.
ORDER BY series_group, nullif(instance_key, 0) NULLS LAST, r.mount_key, metric_name, measurement, r.stream_identity, r.event_timestamp_ns;
