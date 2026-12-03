INSERT INTO metric_descriptors (scope_id, metric_name, metric_unit, metric_kind, aggregation_temporality, is_monotonic, content)
VALUES (?, ?, ?, ?, ?, ?, ?) RETURNING id;
