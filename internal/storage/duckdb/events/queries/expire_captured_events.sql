DELETE FROM events
WHERE rowid IN (
    SELECT live.rowid
    FROM events AS live
    WHERE live.event_timestamp_ns < ?::UBIGINT
      AND EXISTS (
          SELECT 1
          FROM snapshot_db.events AS captured
          WHERE captured.source = live.source
            AND captured.id = live.id
            AND captured.received_timestamp_ns = live.received_timestamp_ns
            AND captured.content = live.content)
    LIMIT ?
);
