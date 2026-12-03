SELECT ordinal, nextval('metric_row_id')
FROM range($1::BIGINT) AS headers(ordinal);
