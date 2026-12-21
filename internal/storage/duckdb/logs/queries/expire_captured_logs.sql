DELETE FROM logs AS live
WHERE live.event_timestamp_ns < ?::UBIGINT
  AND EXISTS (
      SELECT 1
      FROM snapshot_db.logs AS captured
      JOIN snapshot_db.log_scopes AS captured_scope ON captured_scope.id = captured.scope_id
      JOIN snapshot_db.log_resources AS captured_resource ON captured_resource.id = captured_scope.resource_id
      JOIN log_scopes AS live_scope ON live_scope.id = live.scope_id
      JOIN log_resources AS live_resource ON live_resource.id = live_scope.resource_id
      WHERE captured.id = live.id
        AND captured.received_timestamp_ns = live.received_timestamp_ns
        AND captured.event_timestamp_ns = live.event_timestamp_ns
        AND captured.timestamp_ns = live.timestamp_ns
        AND captured.observed_timestamp_ns = live.observed_timestamp_ns
        AND captured.severity_number = live.severity_number
        AND captured.trace_id = live.trace_id
        AND captured.span_id = live.span_id
        AND captured.message IS NOT DISTINCT FROM live.message
        AND captured.content = live.content
        AND captured_scope.content = live_scope.content
        AND captured_resource.content = live_resource.content);
