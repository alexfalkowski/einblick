SELECT matches.id, lower(hex(matches.trace_id)), matches.service_name, matches.operation_name,
       matches.scope_name, matches.status_code, matches.start_timestamp_ns, matches.duration_ns
FROM matches
WHERE (matches.start_timestamp_ns, matches.id) < (?::UHUGEINT, ?::BIGINT)
ORDER BY matches.start_timestamp_ns DESC, matches.id DESC
LIMIT ?;
