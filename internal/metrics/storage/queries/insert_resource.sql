INSERT INTO metric_resources (service_name, service_instance_id, content)
VALUES (?, ?, ?) RETURNING id;
