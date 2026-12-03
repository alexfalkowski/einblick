SELECT content::VARCHAR
FROM metric_points
WHERE stream_identity = ? AND start_timestamp_ns = ?::UBIGINT AND event_timestamp_ns = ?::UBIGINT;
