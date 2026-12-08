DELETE FROM spans WHERE start_timestamp_ns < ?::UBIGINT;
