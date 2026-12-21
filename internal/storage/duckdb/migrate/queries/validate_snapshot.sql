WITH schema_version(version) AS (VALUES (?::BIGINT)), log_schema(table_name, column_name, data_type) AS (VALUES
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
    ('logs', 'severity_number', 'INTEGER'),
    ('logs', 'trace_id', 'BLOB'),
    ('logs', 'span_id', 'BLOB'),
    ('logs', 'systems', 'VARCHAR[]'),
    ('logs', 'message', 'VARCHAR'),
    ('logs', 'content', 'BLOB')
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
    ('spans', 'span_kind', 'INTEGER'),
    ('spans', 'status_code', 'INTEGER'),
    ('spans', 'start_timestamp_ns', 'UBIGINT'),
    ('spans', 'end_timestamp_ns', 'UBIGINT'),
    ('spans', 'duration_ns', 'UBIGINT'),
    ('spans', 'received_timestamp_ns', 'UBIGINT'),
    ('spans', 'content', 'BLOB')
), metric_schema(table_name, column_name, data_type) AS (VALUES
    ('metric_resources', 'id', 'BIGINT'),
    ('metric_resources', 'service_name', 'VARCHAR'),
    ('metric_resources', 'service_instance_id', 'VARCHAR'),
    ('metric_resources', 'content', 'JSON'),
    ('metric_scopes', 'id', 'BIGINT'),
    ('metric_scopes', 'resource_id', 'BIGINT'),
    ('metric_scopes', 'scope_name', 'VARCHAR'),
    ('metric_scopes', 'scope_version', 'VARCHAR'),
    ('metric_scopes', 'content', 'JSON'),
    ('metric_descriptors', 'id', 'BIGINT'),
    ('metric_descriptors', 'scope_id', 'BIGINT'),
    ('metric_descriptors', 'metric_name', 'VARCHAR'),
    ('metric_descriptors', 'metric_unit', 'VARCHAR'),
    ('metric_descriptors', 'metric_kind', 'VARCHAR'),
    ('metric_descriptors', 'aggregation_temporality', 'INTEGER'),
    ('metric_descriptors', 'is_monotonic', 'BOOLEAN'),
    ('metric_descriptors', 'content', 'JSON'),
    ('metric_points', 'id', 'BIGINT'),
    ('metric_points', 'stream_identity', 'BLOB'),
    ('metric_points', 'descriptor_id', 'BIGINT'),
    ('metric_points', 'start_timestamp_ns', 'UBIGINT'),
    ('metric_points', 'event_timestamp_ns', 'UBIGINT'),
    ('metric_points', 'received_timestamp_ns', 'UBIGINT'),
    ('metric_points', 'flags', 'UINTEGER'),
    ('metric_points', 'int_value', 'BIGINT'),
    ('metric_points', 'double_value', 'DOUBLE'),
    ('metric_points', 'sample_count', 'UBIGINT'),
    ('metric_points', 'distribution', 'JSON'),
    ('metric_points', 'attributes', 'JSON'),
    ('metric_points', 'content', 'BLOB')
), event_schema(table_name, column_name, data_type) AS (VALUES
    ('events', 'source', 'VARCHAR'),
    ('events', 'id', 'VARCHAR'),
    ('events', 'event_type', 'VARCHAR'),
    ('events', 'subject', 'VARCHAR'),
    ('events', 'spec_version', 'VARCHAR'),
    ('events', 'cdevents_version', 'VARCHAR'),
    ('events', 'data_schema', 'VARCHAR'),
    ('events', 'data_content_type', 'VARCHAR'),
    ('events', 'extensions', 'JSON'),
    ('events', 'uses_received_time', 'BOOLEAN'),
    ('events', 'event_timestamp_ns', 'UBIGINT'),
    ('events', 'received_timestamp_ns', 'UBIGINT'),
    ('events', 'service_name', 'VARCHAR'),
    ('events', 'environment_id', 'VARCHAR'),
    ('events', 'environment_source', 'VARCHAR'),
    ('events', 'artifact_id', 'VARCHAR'),
    ('events', 'content', 'JSON')
), log_id_defaults(table_name) AS (VALUES
    ('log_resources'),
    ('log_scopes'),
    ('logs')
), present AS (
    SELECT c.table_name, c.column_name, c.data_type, c.column_default
    FROM system.information_schema.columns c
    JOIN system.information_schema.tables t USING (table_catalog, table_schema, table_name)
    WHERE c.table_catalog = system.main.current_database()
        AND c.table_schema = 'main'
        AND t.table_type = 'BASE TABLE'
)
SELECT NOT EXISTS (
    (SELECT * FROM log_schema
     UNION ALL SELECT * FROM trace_schema WHERE (SELECT version FROM schema_version) >= 2
     UNION ALL SELECT * FROM metric_schema WHERE (SELECT version FROM schema_version) >= 3
     UNION ALL SELECT * FROM event_schema WHERE (SELECT version FROM schema_version) >= 4)
    EXCEPT
    SELECT table_name, column_name, data_type FROM present
), NOT EXISTS (
    SELECT table_name FROM log_id_defaults
    EXCEPT
    SELECT table_name FROM present
    WHERE column_name = 'id' AND column_default = 'nextval(''log_id'')'
);
