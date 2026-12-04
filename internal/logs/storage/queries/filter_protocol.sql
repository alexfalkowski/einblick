  AND EXISTS (
      SELECT 1 FROM json_each(l.content, '$.attributes') attribute
      WHERE json_extract_string(attribute.value, '$.key') = 'system'
        AND json_extract_string(attribute.value, '$.value.stringValue') = ?)
