SELECT flags, int_value, double_value, sample_count, distribution::VARCHAR,
       attributes::VARCHAR, content
FROM metric_points
WHERE stream_identity = unhex(?) AND start_timestamp_ns = ?::UBIGINT AND event_timestamp_ns = ?::UBIGINT;
