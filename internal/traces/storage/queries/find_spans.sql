WITH candidates AS (
    SELECT generate_subscripts($1::VARCHAR[], 1) AS ordinal,
           unhex(unnest($1::VARCHAR[])) AS span_identity
)
SELECT candidates.ordinal
FROM candidates
JOIN spans USING (span_identity);
