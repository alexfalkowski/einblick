SELECT EXISTS (
    SELECT 1 FROM system.information_schema.tables
    WHERE table_catalog = ? AND table_schema = 'main' AND table_name = 'metric_points'
);
