-- +goose Up
CREATE TABLE events (
    source VARCHAR NOT NULL,
    id VARCHAR NOT NULL,
    event_type VARCHAR NOT NULL,
    event_timestamp_ns UBIGINT NOT NULL,
    received_timestamp_ns UBIGINT NOT NULL,
    service_name VARCHAR NOT NULL,
    environment_id VARCHAR NOT NULL,
    environment_source VARCHAR,
    artifact_id VARCHAR NOT NULL,
    content JSON NOT NULL,
    PRIMARY KEY (source, id)
);
