INSERT INTO metric_resources BY NAME
SELECT unnest($1::STRUCT(
    id BIGINT,
    service_name VARCHAR,
    service_instance_id VARCHAR,
    content VARCHAR
)[], recursive := true);
