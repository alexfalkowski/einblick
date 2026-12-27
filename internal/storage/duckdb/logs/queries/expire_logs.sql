DELETE FROM logs
WHERE rowid IN (
    SELECT rowid FROM logs
    WHERE event_timestamp_ns < ?::UBIGINT
    LIMIT ?
);
