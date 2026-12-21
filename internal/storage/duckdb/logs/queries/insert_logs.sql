WITH batch AS (
    SELECT unnest($1::UBIGINT[]) AS timestamp_ns,
           unnest($2::UBIGINT[]) AS observed_timestamp_ns,
           unnest($3::INTEGER[]) AS severity_number,
           unhex(unnest($4::VARCHAR[])) AS trace_id,
           unhex(unnest($5::VARCHAR[])) AS span_id,
           unnest($6::VARCHAR[][]) AS systems,
           unnest($7::VARCHAR[]) AS message,
           from_base64(unnest($8::VARCHAR[])) AS content
)
INSERT INTO logs (scope_id, timestamp_ns, observed_timestamp_ns, received_timestamp_ns, event_timestamp_ns,
                  severity_number, trace_id, span_id, systems, message, content)
SELECT $9::BIGINT, timestamp_ns, observed_timestamp_ns, $10::UBIGINT,
       coalesce(nullif(timestamp_ns, 0), nullif(observed_timestamp_ns, 0), $10::UBIGINT),
       severity_number, trace_id, span_id, systems, message, content
FROM batch;
