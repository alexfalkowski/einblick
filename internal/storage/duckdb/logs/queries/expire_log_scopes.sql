DELETE FROM log_scopes AS scope
WHERE NOT EXISTS (SELECT 1 FROM logs WHERE scope_id = scope.id);
