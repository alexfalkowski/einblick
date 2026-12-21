DELETE FROM events AS live
WHERE live.event_timestamp_ns < ?::UBIGINT
  AND EXISTS (
      SELECT 1
      FROM snapshot_db.events AS captured
      WHERE captured.source = live.source
        AND captured.id = live.id
        AND captured.received_timestamp_ns = live.received_timestamp_ns
        AND captured.event_type = live.event_type
        AND captured.spec_version = live.spec_version
        AND captured.subject IS NOT DISTINCT FROM live.subject
        AND captured.data_schema IS NOT DISTINCT FROM live.data_schema
        AND captured.data_content_type IS NOT DISTINCT FROM live.data_content_type
        AND captured.event_timestamp_ns = live.event_timestamp_ns
        AND captured.uses_received_time = live.uses_received_time
        AND captured.extensions = live.extensions
        AND captured.content IS NOT DISTINCT FROM live.content);
