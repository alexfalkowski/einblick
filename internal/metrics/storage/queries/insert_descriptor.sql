INSERT INTO metric_descriptors BY NAME
SELECT unnest($1::STRUCT(
    id BIGINT,
    scope_id BIGINT,
    metric_name VARCHAR,
    metric_unit VARCHAR,
    metric_kind VARCHAR,
    aggregation_temporality INTEGER,
    is_monotonic BOOLEAN,
    content VARCHAR
)[], recursive := true);
