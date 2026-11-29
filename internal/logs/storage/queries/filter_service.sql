  AND l.scope_id IN (
      SELECT s.id FROM log_scopes s
      WHERE s.resource_id IN (
          SELECT r.id FROM log_resources r
          WHERE EXISTS (
              SELECT 1 FROM json_each(r.content, '$.resource.attributes') a
              WHERE json_extract_string(a.value, '$.key') = 'service.name'
                AND json_extract_string(a.value, '$.value.stringValue') = ?)))
