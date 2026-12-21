-- +goose Up
CREATE SEQUENCE metric_row_id;
CREATE TABLE metric_resources (
    id BIGINT PRIMARY KEY DEFAULT nextval('metric_row_id'),
    service_name VARCHAR NOT NULL,
    service_instance_id VARCHAR NOT NULL,
    content JSON NOT NULL
);
CREATE TABLE metric_scopes (
    id BIGINT PRIMARY KEY DEFAULT nextval('metric_row_id'),
    resource_id BIGINT NOT NULL,
    scope_name VARCHAR NOT NULL,
    scope_version VARCHAR NOT NULL,
    content JSON NOT NULL
);
CREATE TABLE metric_descriptors (
    id BIGINT PRIMARY KEY DEFAULT nextval('metric_row_id'),
    scope_id BIGINT NOT NULL,
    metric_name VARCHAR NOT NULL,
    metric_unit VARCHAR NOT NULL,
    metric_kind VARCHAR NOT NULL,
    aggregation_temporality INTEGER NOT NULL,
    is_monotonic BOOLEAN NOT NULL,
    content JSON NOT NULL
);
CREATE TABLE metric_points (
    id BIGINT NOT NULL DEFAULT nextval('metric_row_id'),
    stream_identity BLOB NOT NULL,
    descriptor_id BIGINT NOT NULL,
    start_timestamp_ns UBIGINT NOT NULL,
    event_timestamp_ns UBIGINT NOT NULL,
    received_timestamp_ns UBIGINT NOT NULL,
    flags UINTEGER NOT NULL,
    int_value BIGINT,
    double_value DOUBLE,
    sample_count UBIGINT NOT NULL,
    distribution JSON USING COMPRESSION zstd,
    attributes JSON NOT NULL,
    content BLOB NOT NULL,
    PRIMARY KEY (stream_identity, start_timestamp_ns, event_timestamp_ns)
);
