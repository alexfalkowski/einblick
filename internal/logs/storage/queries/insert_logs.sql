WITH batch AS (
    SELECT unnest($1::VARCHAR[])::UBIGINT AS timestamp_ns,
           unnest($2::VARCHAR[])::UBIGINT AS observed_timestamp_ns,
           unnest($3::VARCHAR[])::JSON AS content
)
INSERT INTO logs (scope_id, timestamp_ns, observed_timestamp_ns, received_timestamp_ns, event_timestamp_ns, content)
SELECT $4::BIGINT, timestamp_ns, observed_timestamp_ns, $5::UBIGINT,
       coalesce(nullif(timestamp_ns, 0), nullif(observed_timestamp_ns, 0), $5::UBIGINT), content
FROM batch;
