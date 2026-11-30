WITH span AS (
    SELECT ?::BLOB AS trace_id, ?::BLOB AS span_id, ?::BIGINT AS scope_id,
           ?::UBIGINT AS start_timestamp_ns, ?::UBIGINT AS end_timestamp_ns,
           ?::UBIGINT AS received_timestamp_ns, ?::JSON AS content
)
INSERT INTO spans (
    span_identity, trace_id, span_id, parent_span_id, scope_id,
    operation_name, span_kind, status_code, start_timestamp_ns, end_timestamp_ns, received_timestamp_ns, content
)
SELECT trace_id || span_id, trace_id, span_id, from_base64(content->>'parentSpanId'), scope_id,
       coalesce(content->>'name', ''), coalesce(content->>'kind', 'SPAN_KIND_UNSPECIFIED'),
       coalesce(content->>'$.status.code', 'STATUS_CODE_UNSET'),
       start_timestamp_ns, end_timestamp_ns, received_timestamp_ns, content
FROM span;
