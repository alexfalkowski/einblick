SELECT resource.service_instance_id
FROM spans span
JOIN trace_scopes scope ON scope.id = span.scope_id
JOIN trace_resources resource ON resource.id = scope.resource_id
WHERE span.start_timestamp_ns BETWEEN $1::UBIGINT AND $2::UBIGINT
  AND ($3::VARCHAR = '' OR resource.service_name = $3)
  AND resource.service_instance_id <> ''
GROUP BY resource.service_instance_id
ORDER BY max(span.start_timestamp_ns) DESC, resource.service_instance_id;
