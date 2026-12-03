DELETE FROM metric_scopes AS header
WHERE NOT EXISTS (SELECT 1 FROM metric_descriptors WHERE scope_id = header.id);
