SELECT min(id) FROM trace_scopes WHERE resource_id = ? AND content = ?::JSON;
