WITH batch AS (
    SELECT unnest($1::VARCHAR[]) AS identity_hex,
           unnest($2::BIGINT[]) AS scope_id,
           unnest($3::VARCHAR[])::UBIGINT AS start_timestamp_ns,
           unnest($4::VARCHAR[])::UBIGINT AS end_timestamp_ns,
           unnest($5::VARCHAR[])::JSON AS content
)
INSERT INTO spans (
    span_identity, trace_id, span_id, parent_span_id, scope_id,
    operation_name, span_kind, status_code, start_timestamp_ns, end_timestamp_ns, received_timestamp_ns, content
)
SELECT unhex(identity_hex), unhex(left(identity_hex, 32)), unhex(right(identity_hex, 16)),
       from_base64(content->>'parentSpanId'), scope_id,
       coalesce(content->>'name', ''), coalesce(content->>'kind', 'SPAN_KIND_UNSPECIFIED'),
       coalesce(content->>'$.status.code', 'STATUS_CODE_UNSET'),
       start_timestamp_ns, end_timestamp_ns, $6::UBIGINT, content
FROM batch;
