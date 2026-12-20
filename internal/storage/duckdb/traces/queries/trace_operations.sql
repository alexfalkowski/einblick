SELECT operation_name
FROM matching_spans
WHERE operation_name <> ''
GROUP BY operation_name
ORDER BY max(start_timestamp_ns) DESC, operation_name;
