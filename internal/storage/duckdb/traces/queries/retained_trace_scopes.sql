WITH retained_scopes AS (
    SELECT id, resource_id FROM trace_scopes
    WHERE id IN (
        SELECT scope_id FROM spans
        WHERE trace_id = ?::BLOB AND start_timestamp_ns >= ?::UBIGINT
    )
)
