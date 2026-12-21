-- +goose Up
CREATE TABLE events (
    source VARCHAR NOT NULL,
    id VARCHAR NOT NULL,
    event_type VARCHAR NOT NULL,
    subject VARCHAR,
    spec_version VARCHAR NOT NULL,
    cdevents_version VARCHAR,
    data_schema VARCHAR,
    data_content_type VARCHAR,
    extensions JSON USING COMPRESSION zstd NOT NULL,
    uses_received_time BOOLEAN NOT NULL,
    event_timestamp_ns UBIGINT NOT NULL,
    received_timestamp_ns UBIGINT NOT NULL,
    service_name VARCHAR,
    environment_id VARCHAR,
    environment_source VARCHAR,
    artifact_id VARCHAR,
    content JSON USING COMPRESSION zstd,
    PRIMARY KEY (source, id)
);
