INSERT INTO metric_scopes BY NAME
SELECT unnest($1::STRUCT(
    id BIGINT,
    resource_id BIGINT,
    scope_name VARCHAR,
    scope_version VARCHAR,
    content VARCHAR
)[], recursive := true);
