-- Only the fixture's repeated timestamp should conflict. Startup logs can share a timestamp.
CREATE UNIQUE INDEX log_write_conflict ON logs (
    (CASE WHEN timestamp_ns = %<timestamp>d THEN timestamp_ns END)
);
