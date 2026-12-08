WITH candidate AS (
    SELECT generate_subscripts($1::VARCHAR[], 1) AS ordinal,
           unhex(unnest($1::VARCHAR[])) AS stream_identity,
           unnest($2::VARCHAR[])::UBIGINT AS start_timestamp_ns,
           unnest($3::VARCHAR[])::UBIGINT AS event_timestamp_ns
)
SELECT candidate.ordinal
FROM candidate
JOIN metric_points USING (stream_identity, start_timestamp_ns, event_timestamp_ns);
