DELETE FROM events
WHERE event_timestamp_ns < ?::UBIGINT;
