DELETE FROM log_resources AS resource
WHERE NOT EXISTS (SELECT 1 FROM log_scopes WHERE resource_id = resource.id);
