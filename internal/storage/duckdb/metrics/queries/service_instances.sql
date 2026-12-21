reporter_activity AS (
    SELECT service_instance_id, service_namespace, max(last_ns) AS last_ns
    FROM service_resources
    GROUP BY service_instance_id, service_namespace
)
SELECT service_instance_id, service_namespace,
       ((last_ns::HUGEINT - $1::HUGEINT + $3::HUGEINT) // $4::HUGEINT)::BIGINT AS last_bucket
FROM reporter_activity
ORDER BY last_ns DESC, service_instance_id;
