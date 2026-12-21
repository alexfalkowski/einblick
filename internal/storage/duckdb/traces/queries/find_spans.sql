WITH candidates AS (
    SELECT generate_subscripts($1::VARCHAR[], 1) AS ordinal,
           unhex(unnest($1::VARCHAR[])) AS span_identity
)
SELECT candidates.ordinal, scope.resource_id, span.scope_id
FROM candidates
JOIN spans AS span USING (span_identity)
JOIN trace_scopes AS scope ON scope.id = span.scope_id;
