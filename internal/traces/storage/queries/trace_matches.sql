WITH filters AS (
    SELECT ?::UBIGINT AS first_ns, ?::UBIGINT AS last_ns,
           ?::VARCHAR AS service, ?::VARCHAR AS operation,
           ?::UBIGINT AS min_duration_ns, ?::VARCHAR AS status_code,
           ?::VARCHAR AS span_selection
),
matches AS (
    SELECT DISTINCT ON (span.trace_id)
           span.id, span.trace_id, coalesce(resource.service_name, '') AS service_name,
           span.operation_name, scope.scope_name, span.status_code, span.start_timestamp_ns, span.duration_ns
    FROM spans span
    JOIN trace_scopes scope ON scope.id = span.scope_id
    JOIN trace_resources resource ON resource.id = scope.resource_id
    CROSS JOIN filters
    WHERE span.start_timestamp_ns BETWEEN filters.first_ns AND filters.last_ns
      AND (filters.span_selection = '' OR (filters.span_selection = 'root' AND span.parent_span_id IS NULL))
      AND (filters.service = '' OR resource.service_name = filters.service)
      AND (filters.operation = '' OR span.operation_name = filters.operation)
      AND span.duration_ns >= filters.min_duration_ns
      AND (filters.status_code = '' OR span.status_code = filters.status_code)
    ORDER BY span.trace_id, span.start_timestamp_ns DESC, span.id DESC
)
