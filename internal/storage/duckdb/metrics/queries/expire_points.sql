DELETE FROM metric_points WHERE event_timestamp_ns < ?::UBIGINT;
