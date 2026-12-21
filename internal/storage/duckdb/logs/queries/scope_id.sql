SELECT min(id) FROM log_scopes WHERE resource_id = ? AND content = ?::JSON;
