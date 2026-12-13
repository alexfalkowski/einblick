SELECT list(id), json(content)::VARCHAR AS header
FROM trace_resources
WHERE id IN (SELECT resource_id FROM retained_scopes)
GROUP BY header
ORDER BY min(id);
