DELETE FROM metric_points
WHERE rowid IN (
    SELECT rowid FROM metric_points
    WHERE event_timestamp_ns < ?::UBIGINT
    LIMIT ?
);
