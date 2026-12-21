WITH matching_spans AS (
    SELECT span.trace_id, span.id, span.span_id, span.start_timestamp_ns, span.operation_name
    FROM spans span
    WHERE span.start_timestamp_ns BETWEEN $1::UBIGINT AND $2::UBIGINT
      AND ($7::VARCHAR = '' OR ($7::VARCHAR = 'root' AND span.parent_span_id IS NULL))
      AND (($3::VARCHAR = '' AND $8::VARCHAR = '' AND $9::VARCHAR = '') OR span.scope_id IN (
          SELECT scope.id
          FROM trace_scopes scope
          JOIN trace_resources resource ON resource.id = scope.resource_id
          WHERE ($3::VARCHAR = '' OR resource.service_name = $3::VARCHAR)
            AND ($8::VARCHAR = '' OR resource.service_instance_id = $8::VARCHAR)
            AND ($9::VARCHAR = '' OR scope.scope_name = 'otel' || $9::VARCHAR
                 OR ends_with(scope.scope_name, '/otel' || $9::VARCHAR))
      ))
      AND ($4::VARCHAR = '' OR span.operation_name = $4::VARCHAR)
      AND span.duration_ns >= $5::UBIGINT
      AND ($6::INTEGER IS NULL OR span.status_code = $6::INTEGER)
)
