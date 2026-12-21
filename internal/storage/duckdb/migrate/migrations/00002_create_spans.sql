-- +goose Up
CREATE SEQUENCE trace_row_id;
CREATE TABLE trace_resources (
    id BIGINT PRIMARY KEY DEFAULT nextval('trace_row_id'),
    service_name VARCHAR,
    service_instance_id VARCHAR,
    content JSON NOT NULL
);
CREATE TABLE trace_scopes (
    id BIGINT PRIMARY KEY DEFAULT nextval('trace_row_id'),
    resource_id BIGINT NOT NULL,
    scope_name VARCHAR NOT NULL,
    content JSON NOT NULL
);
CREATE TABLE spans (
    id BIGINT NOT NULL DEFAULT nextval('trace_row_id'),
    span_identity BLOB PRIMARY KEY,
    trace_id BLOB NOT NULL,
    span_id BLOB NOT NULL,
    parent_span_id BLOB,
    scope_id BIGINT NOT NULL,
    operation_name VARCHAR NOT NULL,
    span_kind INTEGER NOT NULL,
    status_code INTEGER NOT NULL,
    start_timestamp_ns UBIGINT NOT NULL,
    end_timestamp_ns UBIGINT NOT NULL,
    duration_ns UBIGINT GENERATED ALWAYS AS (end_timestamp_ns - start_timestamp_ns) VIRTUAL,
    received_timestamp_ns UBIGINT NOT NULL,
    content BLOB USING COMPRESSION zstd NOT NULL
);
