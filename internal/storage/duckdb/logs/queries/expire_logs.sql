DELETE FROM logs
WHERE event_timestamp_ns < ?::UBIGINT;
