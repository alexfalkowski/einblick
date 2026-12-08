DELETE FROM trace_resources AS resource
WHERE NOT EXISTS (SELECT 1 FROM trace_scopes WHERE resource_id = resource.id);
