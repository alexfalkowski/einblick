DELETE FROM metric_resources AS header
WHERE NOT EXISTS (SELECT 1 FROM metric_scopes WHERE resource_id = header.id);
