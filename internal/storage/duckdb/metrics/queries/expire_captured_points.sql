DELETE FROM metric_points
WHERE rowid IN (
    SELECT live.rowid
    FROM metric_points AS live
    WHERE live.event_timestamp_ns < ?::UBIGINT
      AND EXISTS (
          SELECT 1 FROM snapshot_db.metric_points AS captured
          WHERE captured.stream_identity = live.stream_identity
            AND captured.start_timestamp_ns = live.start_timestamp_ns
            AND captured.event_timestamp_ns = live.event_timestamp_ns
            AND captured.id = live.id
            AND captured.received_timestamp_ns = live.received_timestamp_ns
      )
    LIMIT ?
);
