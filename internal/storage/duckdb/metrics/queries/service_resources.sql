-- Resolve the namespace once per selected resource for both activity and chart readings.
service_resources AS (
    SELECT s.*, r.service_instance_id,
           CASE WHEN r.service_instance_id <> '' THEN coalesce(list_first(list_filter(
               json_transform(r.content, '{"resource":{"attributes":[{"key":"VARCHAR","value":{
                   "stringValue":"VARCHAR"}}]}}').resource.attributes,
               lambda a: a.key = 'service.namespace')).value.stringValue, '') END AS service_namespace,
           CASE WHEN r.service_instance_id = '' THEN r.content END AS anonymous_resource
    FROM selected_resources s JOIN metric_resources r ON r.id = s.resource_id
),
