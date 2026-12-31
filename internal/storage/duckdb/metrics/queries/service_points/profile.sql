-- $1 through $5 are the retention cutoff, inclusive range bounds, bucket offset and bucket width in nanoseconds.
-- $6 through $9 are the service, instance, transports and cumulative temporality.
-- $10 contains the last bucket for each identified reporter. $11 is the window's last bucket.
-- $12 contains the dashboard instruments and their matching and aggregation rules.
WITH RECURSIVE profile AS (
    SELECT unnest($12::STRUCT(
        metric_name VARCHAR, metric_unit VARCHAR, metric_kind VARCHAR, scope_name VARCHAR,
        is_monotonic BOOLEAN, uses_lookback BOOLEAN, series_group VARCHAR,
        server_transport VARCHAR, instrument_measurement VARCHAR
    )[], recursive := true)
),
