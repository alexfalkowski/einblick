SELECT list(id), json(content)::VARCHAR AS header
FROM trace_scopes
WHERE id IN (SELECT id FROM retained_scopes)
GROUP BY header
ORDER BY min(id);
