WITH required(table_name, column_name, data_type) AS (VALUES
    ('goose_db_version', 'id', 'BIGINT'),
    ('goose_db_version', 'version', 'BIGINT'),
    ('goose_db_version', 'applied_at', 'TIMESTAMP'),
    ('log_resources', 'id', 'BIGINT'),
    ('log_resources', 'content', 'JSON'),
    ('log_scopes', 'id', 'BIGINT'),
    ('log_scopes', 'resource_id', 'BIGINT'),
    ('log_scopes', 'content', 'JSON'),
    ('logs', 'id', 'BIGINT'),
    ('logs', 'scope_id', 'BIGINT'),
    ('logs', 'timestamp_ns', 'UBIGINT'),
    ('logs', 'observed_timestamp_ns', 'UBIGINT'),
    ('logs', 'received_timestamp_ns', 'UBIGINT'),
    ('logs', 'event_timestamp_ns', 'UBIGINT'),
    ('logs', 'content', 'JSON')
), present AS (
    SELECT c.table_name, c.column_name, c.data_type
    FROM system.information_schema.columns c
    JOIN system.information_schema.tables t USING (table_catalog, table_schema, table_name)
    WHERE c.table_catalog = system.main.current_database()
        AND c.table_schema = 'main'
        AND t.table_type = 'BASE TABLE'
)
SELECT NOT EXISTS (
    SELECT * FROM required
    EXCEPT
    SELECT * FROM present
);
