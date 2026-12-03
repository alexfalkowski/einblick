DELETE FROM metric_descriptors AS header
WHERE NOT EXISTS (SELECT 1 FROM metric_points WHERE descriptor_id = header.id);
