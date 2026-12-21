SELECT l.id, l.event_timestamp_ns
FROM logs l
WHERE l.event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
  AND (? = '' OR l.severity_number = ?)
  AND (? = '' OR contains(l.message, ?))
  AND (? = '' OR l.trace_id = unhex(?))
