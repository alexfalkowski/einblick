DELETE FROM spans
WHERE rowid IN (
    SELECT rowid FROM spans
    WHERE start_timestamp_ns < ?::UBIGINT
    LIMIT ?
);
