INSERT INTO metric_scopes (resource_id, scope_name, scope_version, content)
VALUES (?, ?, ?, ?) RETURNING id;
