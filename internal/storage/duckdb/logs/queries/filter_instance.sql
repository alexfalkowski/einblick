  AND l.scope_id IN (
      SELECT s.id FROM log_scopes s
      WHERE s.resource_id IN (
          SELECT r.id FROM log_resources r
          WHERE EXISTS (
              SELECT 1 FROM json_each(r.content, '$.resource.attributes') attribute
              WHERE json_extract_string(attribute.value, '$.key') = 'service.instance.id'
                AND json_extract_string(attribute.value, '$.value.stringValue') = ?)))
