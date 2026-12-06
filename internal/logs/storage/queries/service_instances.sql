WITH reporting_resources AS (
    SELECT scope.resource_id, max(log.event_timestamp_ns) AS latest
    FROM logs log JOIN log_scopes scope ON scope.id = log.scope_id
    WHERE log.event_timestamp_ns BETWEEN $1::UBIGINT AND $2::UBIGINT
    GROUP BY scope.resource_id
), attributes AS (
    SELECT reporting.latest, json_transform(resource.content, '{"resource":{"attributes":[{"key":"VARCHAR","value":{"stringValue":"VARCHAR"}}]}}').resource.attributes AS attrs
    FROM reporting_resources reporting JOIN log_resources resource ON resource.id = reporting.resource_id
)
SELECT list_first(list_filter(attrs, lambda a: a.key = 'service.instance.id')).value.stringValue AS instance_id
FROM attributes
WHERE ($3::VARCHAR = '' OR list_first(list_filter(attrs, lambda a: a.key = 'service.name')).value.stringValue = $3)
  AND instance_id <> ''
GROUP BY instance_id
ORDER BY max(latest) DESC, instance_id;
