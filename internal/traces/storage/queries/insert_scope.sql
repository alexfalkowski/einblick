WITH scope AS (SELECT ?::BIGINT AS resource_id, ?::JSON AS content)
INSERT INTO trace_scopes (resource_id, scope_name, content)
SELECT resource_id, coalesce(content->>'$.scope.name', ''), content
FROM scope
RETURNING id;
