WITH log_schema(table_name, column_name, data_type) AS (VALUES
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
), trace_schema(table_name, column_name, data_type) AS (VALUES
    ('trace_resources', 'id', 'BIGINT'),
    ('trace_resources', 'service_name', 'VARCHAR'),
    ('trace_resources', 'service_instance_id', 'VARCHAR'),
    ('trace_resources', 'content', 'JSON'),
    ('trace_scopes', 'id', 'BIGINT'),
    ('trace_scopes', 'resource_id', 'BIGINT'),
    ('trace_scopes', 'scope_name', 'VARCHAR'),
    ('trace_scopes', 'content', 'JSON'),
    ('spans', 'id', 'BIGINT'),
    ('spans', 'span_identity', 'BLOB'),
    ('spans', 'trace_id', 'BLOB'),
    ('spans', 'span_id', 'BLOB'),
    ('spans', 'parent_span_id', 'BLOB'),
    ('spans', 'scope_id', 'BIGINT'),
    ('spans', 'operation_name', 'VARCHAR'),
    ('spans', 'span_kind', 'VARCHAR'),
    ('spans', 'status_code', 'VARCHAR'),
    ('spans', 'start_timestamp_ns', 'UBIGINT'),
    ('spans', 'end_timestamp_ns', 'UBIGINT'),
    ('spans', 'duration_ns', 'UBIGINT'),
    ('spans', 'received_timestamp_ns', 'UBIGINT'),
    ('spans', 'content', 'JSON')
), present AS (
    SELECT c.table_name, c.column_name, c.data_type
    FROM system.information_schema.columns c
    JOIN system.information_schema.tables t USING (table_catalog, table_schema, table_name)
    WHERE c.table_catalog = system.main.current_database()
        AND c.table_schema = 'main'
        AND t.table_type = 'BASE TABLE'
)
SELECT NOT EXISTS (
    (SELECT * FROM log_schema UNION ALL SELECT * FROM trace_schema WHERE ? >= 2)
    EXCEPT
    SELECT * FROM present
);
