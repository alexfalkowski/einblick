SELECT l.id, l.event_timestamp_ns
FROM logs l
WHERE l.event_timestamp_ns BETWEEN ?::UBIGINT AND ?::UBIGINT
  AND (? = '' OR coalesce(json_extract_string(l.content, '$.severityNumber'), 'SEVERITY_NUMBER_UNSPECIFIED') = ?)
  AND (? = '' OR contains(json_extract_string(l.content, '$.body.stringValue'), ?))
  AND (? = '' OR json_extract_string(l.content, '$.traceId') = ?)
