DELETE FROM trace_scopes AS scope
WHERE NOT EXISTS (SELECT 1 FROM spans WHERE scope_id = scope.id);
