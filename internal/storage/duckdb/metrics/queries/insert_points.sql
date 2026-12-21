INSERT INTO metric_points (
    stream_identity, start_timestamp_ns, event_timestamp_ns, descriptor_id,
    flags, int_value, double_value, sample_count, distribution,
    attributes, content, received_timestamp_ns
)
SELECT unhex(unnest($1::VARCHAR[])), unnest($2::UBIGINT[]), unnest($3::UBIGINT[]), unnest($4::BIGINT[]),
       unnest($5::UINTEGER[]), unnest($6::BIGINT[]), unnest($7::DOUBLE[]), unnest($8::UBIGINT[]),
       unnest($9::VARCHAR[])::JSON, unnest($10::VARCHAR[])::JSON, from_base64(unnest($11::VARCHAR[])), $12::UBIGINT;
