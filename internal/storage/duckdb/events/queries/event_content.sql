SELECT content::VARCHAR
FROM events
WHERE source = ? AND id = ?;
