WITH resource AS (SELECT ?::JSON AS content)
INSERT INTO trace_resources (service_name, service_instance_id, content)
SELECT identity.service_name, identity.service_instance_id, resource.content
FROM resource
CROSS JOIN LATERAL (
    SELECT first(attribute.value->>'$.value.stringValue' ORDER BY attribute.id)
               FILTER (WHERE (attribute.value->>'key') = 'service.name') AS service_name,
           first(attribute.value->>'$.value.stringValue' ORDER BY attribute.id)
               FILTER (WHERE (attribute.value->>'key') = 'service.instance.id') AS service_instance_id
    FROM json_each(resource.content, '$.resource.attributes') AS attribute
) AS identity
RETURNING id;
