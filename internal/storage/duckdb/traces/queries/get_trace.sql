WITH bounds AS (
    SELECT ?::BLOB AS trace_id, ?::UBIGINT AS retention_start_ns
)
SELECT span.trace_id, span.span_id, span.parent_span_id,
       span.operation_name, span.span_kind, span.status_code,
       span.start_timestamp_ns::VARCHAR, span.end_timestamp_ns::VARCHAR, span.content, scope.resource_id, scope.id,
       CASE
           WHEN span.parent_span_id IS NULL THEN 'root'
           WHEN parent.span_identity IS NULL THEN 'missing'
           ELSE 'present'
       END AS parent_state
FROM spans span
JOIN trace_scopes scope ON scope.id = span.scope_id
CROSS JOIN bounds
LEFT JOIN spans parent ON parent.span_identity = span.trace_id || span.parent_span_id
    AND parent.start_timestamp_ns >= bounds.retention_start_ns
WHERE span.trace_id = bounds.trace_id AND span.start_timestamp_ns >= bounds.retention_start_ns
ORDER BY span.start_timestamp_ns, span.id;
