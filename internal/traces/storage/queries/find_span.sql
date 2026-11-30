SELECT scope.resource_id, span.scope_id, span.content::VARCHAR
FROM spans AS span
JOIN trace_scopes AS scope ON scope.id = span.scope_id
WHERE span.span_identity = ?::BLOB || ?::BLOB;
