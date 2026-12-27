DELETE FROM events
WHERE rowid IN (
    SELECT rowid FROM events
    WHERE event_timestamp_ns < ?::UBIGINT
    LIMIT ?
);
