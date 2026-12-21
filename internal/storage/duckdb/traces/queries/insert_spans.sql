WITH batch AS (
    SELECT unnest($1::VARCHAR[]) AS identity_hex,
           unnest($2::BIGINT[]) AS scope_id,
           unnest($3::UBIGINT[]) AS start_timestamp_ns,
           unnest($4::UBIGINT[]) AS end_timestamp_ns,
           unhex(nullif(unnest($5::VARCHAR[]), '')) AS parent_span_id,
           unnest($6::VARCHAR[]) AS operation_name,
           unnest($7::INTEGER[]) AS span_kind,
           unnest($8::INTEGER[]) AS status_code,
           from_base64(unnest($9::VARCHAR[])) AS content
)
INSERT INTO spans (
    span_identity, trace_id, span_id, parent_span_id, scope_id,
    operation_name, span_kind, status_code, start_timestamp_ns, end_timestamp_ns, received_timestamp_ns, content
)
SELECT unhex(identity_hex), unhex(left(identity_hex, 32)), unhex(right(identity_hex, 16)),
       parent_span_id, scope_id, operation_name, span_kind, status_code,
       start_timestamp_ns, end_timestamp_ns, $10::UBIGINT, content
FROM batch;
