INSERT INTO metric_points (stream_identity, start_timestamp_ns, event_timestamp_ns, descriptor_id, content, received_timestamp_ns)
SELECT unhex(unnest($1::VARCHAR[])),
       unnest($2::VARCHAR[])::UBIGINT,
       unnest($3::VARCHAR[])::UBIGINT,
       unnest($4::BIGINT[]),
       unnest($5::VARCHAR[])::JSON,
       $6::UBIGINT;
